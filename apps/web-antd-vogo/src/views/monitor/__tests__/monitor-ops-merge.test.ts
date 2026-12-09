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
    const memberSource = readSource('../../../router/routes/modules/member.ts');
    const cmsSource = readSource('../../../router/routes/modules/cms.ts');
    const systemSource = readSource('../../../router/routes/modules/system.ts');
    const monitorSource = readSource('../../../router/routes/modules/monitor.ts');
    const cronSource = readSource('../../system/cron/index.vue');
    const cronLogDrawerSource = readSource('../../system/cron/log-drawer.vue');
    const tenantSource = readSource('../../../router/routes/modules/tenant.ts');
    const devSource = readSource('../../../router/routes/modules/dev.ts');
    const cronApiSource = readSource('../../../api/system/cron.ts');
    const monitorOperationsApiSource = readSource('../../../api/monitor/operations.ts');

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

    expect(cronSource).toContain("import CronLogDrawer from './log-drawer.vue'");
    expect(cronSource).toContain('function handleLogs(record: CronApi.Item)');
    expect(cronSource).toContain('v-access:code="\'system:cron:log-list\'"');
    expect(cronSource).toContain('<CronLogDrawer');
    expect(cronLogDrawerSource).toContain("defineOptions({ name: 'CronLogDrawer' })");
    expect(cronLogDrawerSource).toContain('taskId: props.task?.id');
    expect(cronLogDrawerSource).toContain('v-access:code="\'system:cron:log-retry\'"');
    expect(cronLogDrawerSource).toContain('<TableBatchActions');
    expect(cronLogDrawerSource).toContain('delete-access-code="system:cron:log-clear"');
    expect(cronLogDrawerSource).toContain('deleteRequest: clearCronLogApi');
    expect(cronApiSource).toContain('clearCronLogApi(ids: string[])');

    expect(monitorSource).toContain("title: 'navigation.Monitor'");

    expect(existsSync(routePath('../overview/index.vue'))).toBe(true);
    expect(existsSync(routePath('../../system/cron/log-drawer.vue'))).toBe(true);

    expect(cronApiSource).toContain("'/admin/cron/log/list'");
    expect(cronApiSource).toContain("'/admin/cron/log/detail'");
    expect(cronApiSource).toContain("'/admin/cron/log/retry'");
    expect(cronApiSource).toContain("'/admin/cron/log/clear'");
    expect(cronApiSource).toContain('invokeTarget?: string');
    expect(monitorOperationsApiSource).toContain("'/admin/monitor/overview'");
    expect(monitorOperationsApiSource).toContain("'/admin/monitor/requests/trend'");
  });
});
