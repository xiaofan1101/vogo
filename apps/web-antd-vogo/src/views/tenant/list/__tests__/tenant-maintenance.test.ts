import { describe, expect, it, vi } from 'vitest';

import { maintenanceDetail, maintenanceLabel } from '../maintenance';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, string>) =>
    params
      ? `${key}{${Object.entries(params)
          .map(([k, v]) => `${k}=${v}`)
          .join(',')}}`
      : key,
}));
vi.mock('@vben/utils', () => ({ formatDateTime: (value: string) => `time:${value}` }));

const restoring = {
  maintenanceReason: 'restore' as const,
  maintenanceStartedAt: '2026-12-15T08:00:00Z',
  maintenanceStartedByName: 'admin',
  maintenanceTaskId: '42',
};

describe('平台租户列表的维护状态', () => {
  it('维护中的租户显示「维护中」和原因，悬停看任务、开始时间和发起人', () => {
    expect(maintenanceLabel(restoring)).toContain('tenant.maintenance.tag');
    expect(maintenanceLabel(restoring)).toContain('tenant.maintenance.reasons.restore');
    const detail = maintenanceDetail(restoring);
    expect(detail).toContain('value=42');
    expect(detail).toContain('value=time:2026-12-15T08:00:00Z');
    expect(detail).toContain('value=admin');
  });

  it('不在维护中时不显示', () => {
    const idle = { ...restoring, maintenanceReason: '' as const };
    expect(maintenanceLabel(idle)).toBe('');
    expect(maintenanceDetail(idle)).toBe('');
  });
});
