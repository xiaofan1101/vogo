import { describe, expect, it, vi } from 'vitest';

import {
  canArchive,
  canToggleMaintenance,
  deleteBlockedReason,
  maintenanceDetail,
} from '../maintenance';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, string>) =>
    params
      ? `${key}{${Object.entries(params)
          .map(([k, v]) => `${k}=${v}`)
          .join(',')}}`
      : key,
}));
vi.mock('@vben/utils', () => ({ formatDateTime: (value: string) => `time:${value}` }));

const tenant = {
  archiveState: '' as const,
  id: 't1',
  maintenance: false,
  maintenanceStartedAt: '2026-12-16T08:00:00Z',
  maintenanceStartedByName: 'admin',
  taskRunning: false,
};

describe('平台租户列表的维护、归档和删除', () => {
  it('悬停「维护中」看进入维护的时间和设维护的人', () => {
    const detail = maintenanceDetail(tenant);
    expect(detail).toContain('value=time:2026-12-16T08:00:00Z');
    expect(detail).toContain('value=admin');
  });

  it('平台租户不能设维护；有进行中的任务时不能解除维护', () => {
    expect(canToggleMaintenance(tenant)).toBe(true);
    expect(canToggleMaintenance({ ...tenant, id: 'default' })).toBe(false);
    expect(canToggleMaintenance({ ...tenant, maintenance: true, taskRunning: true })).toBe(false);
  });

  it('只有维护中、没有任务、还没有完成的归档时能归档（失败的可以重新归档）', () => {
    const maintained = { ...tenant, maintenance: true };
    expect(canArchive(tenant)).toBe(false);
    expect(canArchive(maintained)).toBe(true);
    expect(canArchive({ ...maintained, archiveState: 'failed' as const })).toBe(true);
    expect(canArchive({ ...maintained, archiveState: 'archiving' as const })).toBe(false);
    expect(canArchive({ ...maintained, archiveState: 'ready' as const })).toBe(false);
  });

  it('删除只在这次维护期间归档完成后可用，否则变灰并说明原因', () => {
    const maintained = { ...tenant, maintenance: true };
    expect(deleteBlockedReason({ ...maintained, archiveState: 'ready' as const })).toBe('');
    expect(deleteBlockedReason(maintained)).toBe('tenant.deletion.needArchiveHint');
    expect(deleteBlockedReason({ ...maintained, archiveState: 'archiving' as const })).toBe(
      'tenant.deletion.archivingHint',
    );
    expect(deleteBlockedReason({ ...maintained, archiveState: 'failed' as const })).toBe(
      'tenant.deletion.archiveFailedHint',
    );
  });
});
