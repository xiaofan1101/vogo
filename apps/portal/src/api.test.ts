import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError, isNotFoundError, onMemberUnauthorized, request } from './api';
import { copy } from './copy';
import { DEVICE_ID_KEY } from './device-id';

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

function stubFetch(status: number) {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async () => new Response(JSON.stringify({ code: 61, message: '登录已失效' }), { status }),
    ),
  );
}

describe('portal request', () => {
  it('ends the member session when a request with a member token is rejected as unauthorized', async () => {
    const handler = vi.fn();
    onMemberUnauthorized(handler);
    localStorage.setItem('portalToken', 'expired');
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

    await expect(request('/member/profile')).rejects.toThrow();

    expect(handler).not.toHaveBeenCalled();
  });

  it('keeps the HTTP status so pages can tell a missing item from a failure', async () => {
    stubFetch(400);

    const error = await request('/cms/article/detail').catch((reason: unknown) => reason);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(400);
    expect(isNotFoundError(error)).toBe(true);
  });

  it('sends the same device id with every request', async () => {
    const fetchMock = vi.fn(
      async (_url: string, _init?: RequestInit) =>
        new Response(JSON.stringify({ code: 0, data: {} }), { status: 200 }),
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
    const fetchMock = vi.fn(
      async (_url: string, _init?: RequestInit) =>
        new Response(JSON.stringify({ code: 0, data: {} }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(request('/site/config')).resolves.toEqual({});

    expect(new Headers(fetchMock.mock.calls[0]![1]?.headers).has('X-Device-Id')).toBe(false);
  });

  it('treats only 400 and 404 answers as missing content', () => {
    expect(isNotFoundError(new ApiError('文章不存在', 404))).toBe(true);
    expect(isNotFoundError(new ApiError('请求过于频繁', 429))).toBe(false);
    expect(isNotFoundError(new ApiError(copy.requestFailed, 502))).toBe(false);
    expect(isNotFoundError(new TypeError('Failed to fetch'))).toBe(false);
  });
});
