import { BrowserSession } from '@vben/utils';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { requestClient } from '#/api/request';
import { adminBrowser } from '#/utils/browser-session';

const mocks = vi.hoisted(() => ({
  access: { browserSession: 'session', isAccessChecked: false },
  error: vi.fn(),
  expireSession: vi.fn(),
}));
vi.mock('#/store', () => ({ useAuthStore: () => mocks }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => mocks.access }));
vi.mock('ant-design-vue', () => ({ message: { error: mocks.error } }));
vi.mock('#/composables/use-field-access', () => ({
  fieldAwarePayload: (_method: string, _url: string, data: unknown) => data,
}));
vi.mock('#/utils/step-up-notice', () => ({ showStepUpNotice: vi.fn() }));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.clearAllMocks();
  localStorage.clear();
});

async function openTabs() {
  vi.resetModules();
  const prefix = location.protocol === 'https:' ? '__Host-vogo' : 'vogo-dev';
  let proof = 'first';
  vi.spyOn(document, 'cookie', 'get').mockImplementation(() =>
    proof ? `${prefix}-admin-csrf=${proof}` : '',
  );
  const { adminBrowser: first } = await import('#/utils/browser-session');
  const second = new BrowserSession('admin');
  const { requestClient: client } = await import('#/api/request');
  return {
    client,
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

describe('admin account changes before the storage event', () => {
  it('does not start an old page read with the new account cookie', async () => {
    const tabs = await openTabs();
    tabs.setCookie('second');
    const adapter = vi.fn();
    await expect(tabs.client.get('/admin/auth/codes', { adapter })).rejects.toMatchObject({
      code: 'ERR_CANCELED',
    });
    expect(adapter).not.toHaveBeenCalled();
  });

  it.each([200, 401, 403])(
    'discards a delayed %i without showing data or expiring the new session',
    async (status) => {
      const tabs = await openTabs();
      const end = vi.spyOn(tabs.first, 'end');
      const pending = tabs.client.get('/admin/user/info', {
        adapter: async (config) => {
          tabs.switchAccount();
          const data = { code: 0, data: { username: 'first' }, message: 'stale' };
          const response = { config, data, headers: {}, status, statusText: 'delayed' };
          if (status !== 200) throw Object.assign(new Error('stale'), { config, response });
          return response;
        },
      });
      await expect(pending).rejects.toMatchObject({ code: 'ERR_CANCELED' });
      expect(end).not.toHaveBeenCalled();
      expect(mocks.expireSession).not.toHaveBeenCalled();
      expect(mocks.error).not.toHaveBeenCalled();
    },
  );

  it('allows a local login callback, a protected read and logout to rotate the cookie', async () => {
    const tabs = await openTabs();
    await tabs.client.post(
      '/admin/auth/identity/callback',
      {},
      {
        adapter: async (config) => {
          expect(config.headers.get('X-CSRF-Token')).toBe('first');
          tabs.setCookie('callback');
          return {
            config,
            data: { code: 0, data: {} },
            headers: {},
            status: 200,
            statusText: 'OK',
          };
        },
      },
    );
    expect(tabs.first.acceptLogin()).toBe(true);
    await expect(
      tabs.client.get('/admin/auth/codes', {
        adapter: async (config) => ({
          config,
          data: { code: 0, data: ['visible'] },
          headers: {},
          status: 200,
          statusText: 'OK',
        }),
      }),
    ).resolves.toEqual(['visible']);
    await tabs.client.post(
      '/admin/auth/logout',
      {},
      {
        adapter: async (config) => {
          expect(config.headers.get('X-CSRF-Token')).toBe('callback');
          tabs.setCookie('');
          return { config, data: { code: 0 }, headers: {}, status: 200, statusText: 'OK' };
        },
      },
    );
    tabs.first.end();
    expect(tabs.first.hint).toBe('');
  });
});

describe('admin browser requests', () => {
  it('prevents sending credentials from a non-local HTTP page', async () => {
    vi.stubGlobal('location', new URL('http://console.example.org'));
    const adapter = vi.fn();
    await expect(requestClient.post('/admin/auth/login', {}, { adapter })).rejects.toBeDefined();
    expect(adapter).not.toHaveBeenCalled();
  });

  it('sends a CSRF proof on writes and never sends Authorization', async () => {
    vi.spyOn(adminBrowser, 'csrf').mockReturnValue('proof');
    const call = vi.fn();
    await requestClient.post(
      '/admin/auth/unlock',
      {},
      {
        adapter: async (config) => {
          call(config.headers.get('X-CSRF-Token'), config.headers.get('Authorization'));
          return { config, data: { code: 0 }, headers: {}, status: 200, statusText: 'OK' };
        },
      },
    );
    expect(call).toHaveBeenCalledWith('proof', undefined);
  });

  it('never sends the session proof to a different origin', async () => {
    const adapter = vi.fn();
    await expect(
      requestClient.post('https://different.example/path', {}, { adapter }),
    ).rejects.toBeDefined();
    expect(adapter).not.toHaveBeenCalled();
  });

  it('ends the active session on a 401 without recursively submitting logout', async () => {
    vi.spyOn(adminBrowser, 'hint', 'get').mockReturnValue('session');
    const end = vi.spyOn(adminBrowser, 'end').mockImplementation(() => {});
    for (const url of ['/admin/user/info', '/admin/auth/logout']) {
      await expect(
        requestClient.get(url, {
          adapter: async (config) => {
            throw Object.assign(new Error('Unauthorized'), { config, response: { status: 401 } });
          },
        }),
      ).rejects.toBeDefined();
    }
    expect(end).toHaveBeenCalledOnce();
    expect(mocks.expireSession).toHaveBeenCalledOnce();
  });
});
