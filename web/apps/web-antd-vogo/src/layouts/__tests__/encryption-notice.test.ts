import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { setEncryptionConfigured } from '../encryption-notice';
import EncryptionNotice from '../encryption-notice.vue';

const mocks = vi.hoisted(() => ({
  codes: ['server-center:encryption:list'],
  push: vi.fn(),
  status: vi.fn(),
  tenantId: 'default',
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: mocks.push }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('@vben/stores', () => ({
  useUserStore: () => ({ userInfo: { tenantId: mocks.tenantId } }),
}));
vi.mock('#/api/server-center/encryption', () => ({ getEncryptionStatusApi: mocks.status }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountNotice() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(EncryptionNotice) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function notice() {
  return document.querySelector<HTMLElement>('[data-test="encryption-notice"]');
}

beforeEach(() => {
  mocks.codes = ['server-center:encryption:list'];
  mocks.tenantId = 'default';
  mocks.status.mockResolvedValue({ configured: false });
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  vi.clearAllMocks();
});

describe('missing encryption master key notice', () => {
  it('tells platform users who can view the master key and links to its page in Server Center', async () => {
    await mountNotice();

    expect(notice()?.textContent).toContain('server-center.encryption.notConfiguredNotice');

    document.querySelector<HTMLButtonElement>('[data-test="encryption-notice-link"]')!.click();
    expect(mocks.push).toHaveBeenCalledWith('/server-center/encryption');
  });

  it('stays hidden once the master key is configured', async () => {
    mocks.status.mockResolvedValue({ configured: true });

    await mountNotice();

    expect(mocks.status).toHaveBeenCalledTimes(1);
    expect(notice()).toBeNull();
  });

  it('disappears after the master key group reads the saved configuration', async () => {
    await mountNotice();
    expect(notice()).not.toBeNull();

    setEncryptionConfigured(true);
    await flush();

    expect(notice()).toBeNull();
  });

  it('is not shown to tenant users', async () => {
    mocks.tenantId = 'acme';

    await mountNotice();

    expect(mocks.status).not.toHaveBeenCalled();
    expect(notice()).toBeNull();
  });

  it('is not shown to platform users without the view permission', async () => {
    mocks.codes = [];

    await mountNotice();

    expect(mocks.status).not.toHaveBeenCalled();
    expect(notice()).toBeNull();
  });
});
