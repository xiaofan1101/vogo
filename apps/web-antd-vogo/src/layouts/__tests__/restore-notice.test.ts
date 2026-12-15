import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { setTenantRestoring } from '#/utils/tenant-restoring';

import { RESTORE_RECHECK_INTERVAL_MS } from '../restore-notice';
import RestoreNotice from '../restore-notice.vue';

const mocks = vi.hoisted(() => ({ userInfo: undefined as any, userInfoApi: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, string>) =>
    params ? `${key}(${Object.values(params).join('|')})` : key,
}));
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
  const app = createApp({ render: () => h(RestoreNotice) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function notice() {
  return document.querySelector<HTMLElement>('[data-test="restore-notice"]');
}

beforeEach(() => {
  vi.useFakeTimers();
  mocks.userInfo = reactive({ userInfo: { tenantMaintenanceReason: '' } });
  mocks.userInfoApi.mockResolvedValue({ tenantMaintenanceReason: '' });
  setTenantRestoring('');
});
afterEach(() => {
  cleanup.splice(0).forEach((fn) => fn());
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('租户恢复数据时后台顶部的提示条', () => {
  it('打开页面时按用户信息里的维护状态显示，注明原因', async () => {
    mocks.userInfo.userInfo.tenantMaintenanceReason = 'member_restore';
    await mountNotice();

    expect(notice()?.textContent).toContain('tenant.maintenance.notice');
    expect(notice()?.title).toContain('tenant.maintenance.reasons.member_restore');
  });

  it('不在维护中时不显示，也不再查', async () => {
    await mountNotice();
    await vi.advanceTimersByTimeAsync(RESTORE_RECHECK_INTERVAL_MS * 2);

    expect(notice()).toBeNull();
    expect(mocks.userInfoApi).not.toHaveBeenCalled();
  });

  it('写操作被拒后立即显示；恢复结束后再查到不在维护中时消失', async () => {
    await mountNotice();
    setTenantRestoring('unknown');
    await flush();
    expect(notice()?.title).toBe('tenant.maintenance.notice');

    mocks.userInfoApi.mockResolvedValueOnce({ tenantMaintenanceReason: 'restore' });
    await vi.advanceTimersByTimeAsync(RESTORE_RECHECK_INTERVAL_MS);
    await flush();
    expect(notice()?.title).toContain('tenant.maintenance.reasons.restore');

    await vi.advanceTimersByTimeAsync(RESTORE_RECHECK_INTERVAL_MS);
    await flush();
    expect(notice()).toBeNull();
    expect(mocks.userInfoApi).toHaveBeenCalledTimes(2);
  });
});
