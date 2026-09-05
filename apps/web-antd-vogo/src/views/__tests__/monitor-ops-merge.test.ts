import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function routePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

describe('system ops menu merge', () => {
  it('keeps system status pages separate from the real monitor overview', () => {
    const memberSource = readSource('../../router/routes/modules/member.ts');
    const cmsSource = readSource('../../router/routes/modules/cms.ts');
    const systemSource = readSource('../../router/routes/modules/system.ts');
    const monitorSource = readSource('../../router/routes/modules/monitor.ts');
    const cronSource = readSource('../../views/system/cron/index.vue');
    const cronLogDrawerSource = readSource('../../views/system/cron/log-drawer.vue');
    const tenantSource = readSource('../../router/routes/modules/tenant.ts');
    const devSource = readSource('../../router/routes/modules/dev.ts');
    const cronApiSource = readSource('../../api/system/cron.ts');
    const systemStatusApiSource = readSource('../../api/system/status.ts');
    const monitorOperationsApiSource = readSource('../../api/monitor/operations.ts');

    expect(systemSource).toContain('order: 1');
    expect(monitorSource).toContain('order: 2');
    expect(tenantSource).toContain('order: 3');
    expect(memberSource).toContain('order: 4');
    expect(cmsSource).toContain('order: 5');
    expect(devSource).toContain('order: 6');
    expect(systemSource).toContain("title: 'navigation.System'");
    expect(systemSource).toContain("name: 'MenuManagement'");
    expect(systemSource).toContain("path: '/system/menu'");
    expect(systemSource).toContain("title: 'navigation.MenuManagement'");
    expect(systemSource).not.toContain("path: '/system/cron-log'");
    expect(systemSource).toContain("path: '/system/migration'");
    expect(systemSource).toContain("path: '/system/storage'");
    expect(systemSource).not.toContain('#/views/system/cron-log/index.vue');
    expect(systemSource).toContain('#/views/system/migration/index.vue');
    expect(systemSource).toContain('#/views/system/storage/index.vue');
    expect(systemSource).toContain("title: 'navigation.SystemMigration'");
    expect(systemSource).toContain("title: 'navigation.SystemStorage'");
    expect(systemSource).toContain("name: 'SystemMigration'");
    expect(systemSource).toContain("name: 'SystemStorage'");
    expect(systemSource).not.toContain('运维总览');

    expect(cronSource).toContain("import CronLogDrawer from './log-drawer.vue'");
    expect(cronSource).toContain('function handleLogs(record: CronApi.Item)');
    expect(cronSource).toContain('v-access:code="\'system:cron:log-list\'"');
    expect(cronSource).toContain('<CronLogDrawer');
    expect(cronLogDrawerSource).toContain("defineOptions({ name: 'CronLogDrawer' })");
    expect(cronLogDrawerSource).toContain('taskName: props.task.name');
    expect(cronLogDrawerSource).toContain('invokeTarget: props.task.invokeTarget');
    expect(cronLogDrawerSource).toContain('v-access:code="\'system:cron:log-retry\'"');
    expect(cronLogDrawerSource).toContain('<TableBatchActions');
    expect(cronLogDrawerSource).toContain('delete-access-code="system:cron:log-clear"');
    expect(cronLogDrawerSource).toContain('deleteRequest: clearCronLogApi');
    expect(cronApiSource).toContain('clearCronLogApi(ids: string[])');

    expect(monitorSource).toContain("title: 'navigation.Monitor'");
    expect(monitorSource).not.toContain('运维总览');
    expect(monitorSource).not.toContain("path: '/monitor/cron-log'");
    expect(monitorSource).not.toContain("path: '/monitor/migration'");
    expect(monitorSource).not.toContain("path: '/monitor/storage'");
    expect(monitorSource).not.toContain('#/views/monitor/cron-log');
    expect(monitorSource).not.toContain('#/views/monitor/migration');
    expect(monitorSource).not.toContain('#/views/monitor/storage');
    expect(monitorSource).not.toContain('#/views/ops');
    expect(monitorSource).not.toContain('运维管理');

    expect(existsSync(routePath('../../router/routes/modules/ops.ts'))).toBe(false);
    expect(existsSync(routePath('../../api/ops/ops.ts'))).toBe(false);
    expect(existsSync(routePath('../../api/monitor/ops.ts'))).toBe(false);
    expect(existsSync(routePath('../../api/system/ops.ts'))).toBe(false);
    expect(existsSync(routePath('../../views/monitor/overview/index.vue'))).toBe(true);
    expect(existsSync(routePath('../../views/system/cron-log/index.vue'))).toBe(false);
    expect(existsSync(routePath('../../views/system/cron/log-drawer.vue'))).toBe(true);
    expect(existsSync(routePath('../../views/system/migration/index.vue'))).toBe(true);
    expect(existsSync(routePath('../../views/system/storage/index.vue'))).toBe(true);

    expect(cronApiSource).toContain("'/admin/cron/log/list'");
    expect(cronApiSource).toContain("'/admin/cron/log/detail'");
    expect(cronApiSource).toContain("'/admin/cron/log/retry'");
    expect(cronApiSource).toContain("'/admin/cron/log/clear'");
    expect(cronApiSource).not.toContain('/admin/system/cron-log');
    expect(cronApiSource).not.toContain('SystemCronLog');
    expect(cronApiSource).toContain('invokeTarget?: string');
    expect(systemStatusApiSource).not.toContain("'/admin/system/cron-log/list'");
    expect(systemStatusApiSource).toContain("'/admin/system/migration/list'");
    expect(systemStatusApiSource).toContain("'/admin/system/storage'");
    expect(systemStatusApiSource).not.toContain("'/admin/monitor/cron-log/list'");
    expect(systemStatusApiSource).not.toContain("'/admin/monitor/migration/list'");
    expect(systemStatusApiSource).not.toContain("'/admin/monitor/storage'");
    expect(systemStatusApiSource).not.toContain("'/admin/monitor/overview'");
    expect(systemStatusApiSource).not.toContain("'/admin/monitor/health'");
    expect(systemStatusApiSource).not.toContain("'/admin/ops");
    expect(monitorOperationsApiSource).toContain("'/admin/monitor/overview'");
    expect(monitorOperationsApiSource).toContain("'/admin/monitor/requests/trend'");
  });
});
