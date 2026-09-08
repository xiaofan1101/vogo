import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const monorepoAppRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const appRoot = existsSync(monorepoAppRoot) ? monorepoAppRoot : join(process.cwd(), 'src');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

describe('status column consistency', () => {
  it('uses one guarded small switch for editable binary statuses', () => {
    const component = readSource('components/table-status-switch.vue');
    expect(component).toContain("defineOptions({ name: 'TableStatusSwitch' })");
    expect(component).toContain('<a-switch');
    expect(component).toContain('size="small"');
    expect(component).toContain(':loading="loading"');
    expect(component).toContain("$t('operations.common.enabled')");
    expect(component).toContain("$t('operations.common.disabled')");
    expect(component).toContain('await props.request(checked)');

    const expectedSwitchCounts: Record<string, number> = {
      'views/agent-manager/configuration/index.vue': 2,
      'views/agent-manager/environments/index.vue': 1,
      'views/agent-manager/nodes/index.vue': 1,
      'views/cms/block/index.vue': 1,
      'views/cms/category/index.vue': 1,
      'views/cms/docs/index.vue': 1,
      'views/cms/page/index.vue': 1,
      'views/config-center/access/index.vue': 1,
      'views/config-center/config/index.vue': 2,
      'views/member/group/index.vue': 1,
      'views/member/level/index.vue': 1,
      'views/member/list/index.vue': 1,
      'views/member/menu/index.vue': 1,
      'views/monitor/alert-rule/index.vue': 1,
      'views/notification-center/sms-template.vue': 1,
      'views/notification-center/sms-variable.vue': 1,
      'views/system/app-config/components/app-config-table.vue': 1,
      'views/system/cron/index.vue': 1,
      'views/system/dict/data.vue': 1,
      'views/system/dict/index.vue': 1,
      'views/system/menu/index.vue': 1,
      'views/notification-center/publish.vue': 1,
      'views/system/post/index.vue': 1,
      'views/system/role/index.vue': 1,
      'views/system/user/index.vue': 1,
      'views/task-center/alerts/rules-panel.vue': 1,
      'views/task-center/configuration/index.vue': 1,
      'views/task-center/jobs/index.vue': 1,
      'views/tenant/package/index.vue': 1,
    };

    for (const [path, expectedCount] of Object.entries(expectedSwitchCounts)) {
      const switches = readSource(path).match(/<TableStatusSwitch\b/g) ?? [];
      expect(switches.length, path).toBe(expectedCount);
    }
  });

  it('keeps detail, lifecycle, and multi-state status displays readonly', () => {
    for (const path of [
      'views/agent-manager/diagnostics/index.vue',
      'views/cms/article/index.vue',
      'views/config-center/releases/index.vue',
      'views/member/notice/index.vue',
      'views/monitor/alert-incident/index.vue',
      'views/monitor/server/index.vue',
      'views/notification-center/sms-log.vue',
      'views/system/cron/log-drawer.vue',
      'views/system/dept/index.vue',
      'views/system/dept/members.vue',
      'views/system/export-task/index.vue',
      'views/system/login-log/index.vue',
      'views/system/migration/index.vue',
      'views/system/oper-log/index.vue',
      'views/system/queue/index.vue',
      'views/task-center/alerts/events-panel.vue',
      'views/task-center/executions/detail-drawer.vue',
      'views/task-center/executions/index.vue',
      'views/tenant/backup/index.vue',
      'views/tenant/commerce/index.vue',
      'views/tenant/list/index.vue',
    ]) {
      expect(readSource(path), path).not.toContain('<TableStatusSwitch');
    }
  });

  it('provides dedicated status APIs instead of reusing full-row save APIs', () => {
    const routes: Record<string, string[]> = {
      'api/agent-manager/index.ts': ['configurations/status'],
      'api/cms/cms.ts': ['block/status', 'category/status', 'page/status'],
      'api/cms/document.ts': ['doc/category/status'],
      'api/config-center/index.ts': ['apps/status', 'items/status'],
      'api/job-center/index.ts': ['agent-configurations/status'],
      'api/member/member.ts': ['group/status', 'level/status', 'menu/status'],
      'api/system/app-config.ts': ['app-config/status'],
      'api/system/dept.ts': ['dept/status'],
      'api/system/menu.ts': ['menu/status'],
    };

    for (const [path, fragments] of Object.entries(routes)) {
      const source = readSource(path);
      for (const fragment of fragments) {
        expect(source, `${path}:${fragment}`).toContain(fragment);
      }
    }
  });
});
