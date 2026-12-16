import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { setTenantMaintenance } from '#/utils/tenant-maintenance';

import { MAINTENANCE_RECHECK_INTERVAL_MS } from '../maintenance-notice';
import MaintenanceNotice from '../maintenance-notice.vue';

const mocks = vi.hoisted(() => ({ userInfo: undefined as any, userInfoApi: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('#/api/core/user', () => ({ getUserInfoApi: mocks.userInfoApi }));
vi.mock('@vben/stores', () => ({ useUserStore: () => mocks.userInfo }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await Promise.resolve();
  }
}

async function mountNotice() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(MaintenanceNotice) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function tag() {
  return document.querySelector<HTMLElement>('[data-test="maintenance-tag"]');
}

beforeEach(() => {
  vi.useFakeTimers();
  mocks.userInfo = reactive({ userInfo: { tenantMaintenance: '' } });
  mocks.userInfoApi.mockResolvedValue({ tenantMaintenance: '' });
  setTenantMaintenance('');
});
afterEach(() => {
  cleanup.splice(0).forEach((fn) => fn());
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('后台顶部中间的「维护中」', () => {
  it('打开页面时按用户信息里的维护状态显示「维护中」', async () => {
    mocks.userInfo.userInfo.tenantMaintenance = 'platform';
    await mountNotice();

    expect(tag()?.textContent).toContain('tenant.maintenance.tag');
  });

  it('不在维护中时不显示，也不再查', async () => {
    await mountNotice();
    await vi.advanceTimersByTimeAsync(MAINTENANCE_RECHECK_INTERVAL_MS * 2);

    expect(tag()).toBeNull();
    expect(mocks.userInfoApi).not.toHaveBeenCalled();
  });

  it('写操作被拒后立即显示；维护解除后再查到不在维护中时消失', async () => {
    await mountNotice();
    setTenantMaintenance('unknown');
    await flush();
    expect(tag()).not.toBeNull();

    mocks.userInfoApi.mockResolvedValueOnce({ tenantMaintenance: 'tenant' });
    await vi.advanceTimersByTimeAsync(MAINTENANCE_RECHECK_INTERVAL_MS);
    await flush();
    expect(tag()).not.toBeNull();

    await vi.advanceTimersByTimeAsync(MAINTENANCE_RECHECK_INTERVAL_MS);
    await flush();
    expect(tag()).toBeNull();
    expect(mocks.userInfoApi).toHaveBeenCalledTimes(2);
  });
});
