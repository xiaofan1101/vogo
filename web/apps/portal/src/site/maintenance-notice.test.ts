import { afterEach, describe, expect, it, vi } from 'vitest';

import { request } from '../api';
import { setTenantInMaintenance, tenantInMaintenance } from './maintenance-notice';

afterEach(() => {
  vi.unstubAllGlobals();
  setTenantInMaintenance(false);
});

describe('租户维护中时门户的提示条', () => {
  it('修改被「维护中」拒绝时显示提示条，别的报错不显示', async () => {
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
    expect(tenantInMaintenance.value).toBe(false);

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        Response.json(
          {
            code: 10_003,
            message: '租户维护中，只能查看、不能修改。',
            reason: 'tenancy.tenant_in_maintenance',
          },
          { status: 403 },
        ),
      ),
    );
    await expect(request('/member/checkin', { method: 'POST' })).rejects.toThrow(
      '租户维护中，只能查看、不能修改。',
    );
    expect(tenantInMaintenance.value).toBe(true);
  });
});
