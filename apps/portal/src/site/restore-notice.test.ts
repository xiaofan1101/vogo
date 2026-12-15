import { afterEach, describe, expect, it, vi } from 'vitest';

import { request } from '../api';
import { setTenantRestoring, tenantRestoring } from './restore-notice';

afterEach(() => {
  vi.unstubAllGlobals();
  setTenantRestoring(false);
});

describe('租户恢复数据时门户的提示条', () => {
  it('修改被「租户正在恢复数据」拒绝时显示提示条，别的报错不显示', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        Response.json(
          { code: 10_003, message: '其他报错', reason: 'access.open_api_forbidden' },
          { status: 403 },
        ),
      ),
    );
    await expect(request('/member/checkin', { method: 'POST' })).rejects.toThrow('其他报错');
    expect(tenantRestoring.value).toBe(false);

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        Response.json(
          {
            code: 10_003,
            message: '租户正在恢复数据，请稍后再试',
            reason: 'tenancy.tenant_restoring',
          },
          { status: 403 },
        ),
      ),
    );
    await expect(request('/member/checkin', { method: 'POST' })).rejects.toThrow(
      '租户正在恢复数据，请稍后再试',
    );
    expect(tenantRestoring.value).toBe(true);
  });
});
