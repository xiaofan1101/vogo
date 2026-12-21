import { afterEach, describe, expect, it, vi } from 'vitest';

import { BrowserSession } from '../../../packages/utils/src/browser-session';
import { ApiError, isNotFoundError, onMemberUnauthorized, request } from './api';
import { copy } from './copy';
import { DEVICE_ID_KEY } from './device-id';
import { memberBrowser } from './member/browser-session';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

function stubFetch(status: number) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => Response.json({ code: 61, message: '登录已失效' }, { status })),
  );
}

async function openTabs() {
  vi.resetModules();
  const prefix = location.protocol === 'https:' ? '__Host-vogo' : 'vogo-dev';
  let proof = 'first';
  vi.spyOn(document, 'cookie', 'get').mockImplementation(() =>
    proof ? `${prefix}-member-csrf=${proof}` : '',
  );
  const { memberBrowser: first } = await import('./member/browser-session');
  const second = new BrowserSession('member');
  const api = await import('./api');
  return {
    api,
    first,
    setCookie(value: string) {
      proof = value;
    },
    switchAccount() {
      proof = 'second';
      expect(second.acceptLogin()).toBe(true);
    },
  };
}

describe('member account changes before the storage event', () => {
  it('does not request another account’s profile and keeps public articles available', async () => {
    const tabs = await openTabs();
    tabs.setCookie('second');
    const call = vi.fn(async () => Response.json({ code: 0, data: 'public' }));
    vi.stubGlobal('fetch', call);
    await expect(tabs.api.getProfileApi()).rejects.toMatchObject({ name: 'AbortError' });
    expect(call).not.toHaveBeenCalled();
    await expect(tabs.api.request('/cms/articles')).resolves.toBe('public');
  });

  it.each([200, 401])('checks again after reading a delayed %i response body', async (status) => {
    const tabs = await openTabs();
    const unauthorized = vi.fn();
    tabs.api.onMemberUnauthorized(unauthorized);
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        status,
        ok: status === 200,
        async json() {
          tabs.switchAccount();
          return { code: 0, data: { username: 'first' } };
        },
      })),
    );
    await expect(tabs.api.getProfileApi()).rejects.toMatchObject({ name: 'AbortError' });
    expect(unauthorized).not.toHaveBeenCalled();
  });

  it('drops a mixed profile and menu load instead of publishing it in the old tab', async () => {
    const tabs = await openTabs();
    const { useMember } = await import('./member/use-member');
    const member = useMember();
    const call = vi.fn(async (url: string) => {
      if (url.endsWith('/member/menus')) tabs.switchAccount();
      return Response.json({ code: 0, data: { username: 'first', items: [{ name: 'second' }] } });
    });
    vi.stubGlobal('fetch', call);
    await member.load();
    expect(call).toHaveBeenCalledTimes(6);
    expect(member.state.profile).toBeUndefined();
    expect(member.state.menus).toEqual([]);
    expect(member.state.loading).toBe(false);
  });

  it('keeps the new profile busy while a previous local login finishes loading', async () => {
    const tabs = await openTabs();
    const { useMember } = await import('./member/use-member');
    const member = useMember();
    const waiting: ((value: Response) => void)[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((resolve) => waiting.push(resolve))),
    );
    const oldLoad = member.load();
    tabs.setCookie('next');
    expect(tabs.first.acceptLogin()).toBe(true);
    const freshLoad = member.load();
    waiting[0]?.(Response.json({ code: 0, data: { username: 'old', mfaSetupRequired: true } }));
    await oldLoad;
    expect(member.state.loading).toBe(true);
    expect(member.state.profile).toBeUndefined();
    waiting[1]?.(Response.json({ code: 0, data: { username: 'next', mfaSetupRequired: true } }));
    await freshLoad;
    expect(member.state.loading).toBe(false);
    expect(member.state.profile?.username).toBe('next');
  });

  it('does not sign out a new local login when an earlier logout request fails', async () => {
    const tabs = await openTabs();
    const { useMember } = await import('./member/use-member');
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        tabs.setCookie('next');
        tabs.first.acceptLogin();
        throw new TypeError('network');
      }),
    );
    await useMember().logout();
    expect(tabs.first.hint).toBe('next');
    expect(new BrowserSession('member').hint).toBe('next');
  });

  it('allows a local callback, a profile read and a confirmed logout', async () => {
    const tabs = await openTabs();
    const proofs: (null | string)[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init: RequestInit) => {
        proofs.push(new Headers(init.headers).get('X-CSRF-Token'));
        if (url.endsWith('/oauth/complete')) {
          tabs.setCookie('callback');
          return Response.json({ code: 0, data: { status: 'authenticated' } });
        }
        if (url.endsWith('/logout')) {
          tabs.setCookie('');
        }
        return Response.json({ code: 0, data: { username: 'callback' } });
      }),
    );
    await tabs.api.request('/member/oauth/complete', { method: 'POST' });
    expect(tabs.first.hint).toBe('callback');
    await expect(tabs.api.getProfileApi()).resolves.toMatchObject({ username: 'callback' });
    const { useMember } = await import('./member/use-member');
    await useMember().logout();
    expect(tabs.first.hint).toBe('');
    expect(proofs).toEqual(['first', null, 'callback']);
  });
});

describe('portal request', () => {
  it('prevents sending credentials from a non-local HTTP page', async () => {
    vi.stubGlobal('location', new URL('http://example.org'));
    const call = vi.fn();
    vi.stubGlobal('fetch', call);
    await expect(request('/member/login', { method: 'POST' })).rejects.toThrow(copy.cookieRequired);
    expect(call).not.toHaveBeenCalled();
  });

  it('sends same-origin writes with the member proof and no bearer credentials', async () => {
    vi.spyOn(memberBrowser, 'csrf').mockReturnValue('member-proof');
    const call = vi.fn(async (_url: string, _options: RequestInit) =>
      Response.json({ code: 0, data: {} }),
    );
    vi.stubGlobal('fetch', call);
    await request('/member/checkin', { method: 'POST' });
    const init = call.mock.calls.at(0)?.[1];
    expect(init?.credentials).toBe('same-origin');
    const headers = new Headers(init?.headers);
    expect(headers.get('X-CSRF-Token')).toBe('member-proof');
    expect(headers.has('Authorization')).toBe(false);
  });

  it('waits for a real session and never starts one for MFA tickets', async () => {
    const accept = vi.spyOn(memberBrowser, 'acceptLogin').mockReturnValue(false);
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          Response.json({ code: 0, data: { mfaRequired: true, mfaTicket: 'ticket' } }),
        )
        .mockResolvedValueOnce(Response.json({ code: 0, data: { status: 'authenticated' } })),
    );
    await request('/member/login', { method: 'POST' });
    expect(accept).not.toHaveBeenCalled();
    await expect(request('/member/mfa/verify', { method: 'POST' })).rejects.toThrow(
      copy.cookieRequired,
    );
    expect(accept).toHaveBeenCalledOnce();
  });

  it('ends the member session when an authenticated member request is rejected as unauthorized', async () => {
    const handler = vi.fn();
    onMemberUnauthorized(handler);
    vi.spyOn(memberBrowser, 'hint', 'get').mockReturnValue('session');
    stubFetch(401);

    await expect(request('/member/profile')).rejects.toThrow('登录已失效');

    expect(handler).toHaveBeenCalledTimes(1);
  });

  it('reports a readable failure when the gateway answers with a non-JSON page', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('<html>502 Bad Gateway</html>', { status: 502 })),
    );

    await expect(request('/site/config')).rejects.toThrow(copy.requestFailed);
  });

  it('leaves anonymous requests alone when they are rejected as unauthorized', async () => {
    const handler = vi.fn();
    onMemberUnauthorized(handler);
    stubFetch(401);

    await expect(request('/member/profile')).rejects.toThrow('登录已失效');

    expect(handler).not.toHaveBeenCalled();
  });

  it('keeps the HTTP status so pages can tell a missing item from a failure', async () => {
    stubFetch(400);

    const error = await request('/cms/article/detail').catch((error_: unknown) => error_);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(400);
    expect(isNotFoundError(error)).toBe(true);
  });

  it('sends the same device id with every request', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      Response.json({ code: 0, data: {} }, { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await request('/site/config');
    await request('/member/profile');

    const ids = fetchMock.mock.calls.map(([, init]) =>
      new Headers(init?.headers).get('X-Device-Id'),
    );
    expect(ids[0]).toMatch(/^[\w-]{32}$/);
    expect(ids[1]).toBe(ids[0]);
    expect(localStorage.getItem(DEVICE_ID_KEY)).toBe(ids[0]);
  });

  it('sends requests without a device id when it cannot be saved', async () => {
    vi.stubGlobal('localStorage', {
      getItem: () => null,
      setItem: () => {
        throw new DOMException('quota exceeded', 'QuotaExceededError');
      },
    });
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      Response.json({ code: 0, data: {} }, { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(request('/site/config')).resolves.toEqual({});

    expect(new Headers(fetchMock.mock.calls[0][1]?.headers).has('X-Device-Id')).toBe(false);
  });

  it('treats only 400 and 404 answers as missing content', () => {
    expect(isNotFoundError(new ApiError('文章不存在', 404))).toBe(true);
    expect(isNotFoundError(new ApiError('请求过于频繁', 429))).toBe(false);
    expect(isNotFoundError(new ApiError(copy.requestFailed, 502))).toBe(false);
    expect(isNotFoundError(new TypeError('Failed to fetch'))).toBe(false);
  });
});
