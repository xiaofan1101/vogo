import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const monorepoAppRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const appRoot = existsSync(monorepoAppRoot) ? monorepoAppRoot : join(process.cwd(), 'src');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

describe('table batch operation consistency', () => {
  it('provides one shared guarded batch action bar', () => {
    const source = readSource('components/table-batch-actions.vue');
    expect(source).toContain("defineOptions({ name: 'TableBatchActions' })");
    expect(source).toContain("$t('operations.common.selectedCount'");
    expect(source).toContain("$t('operations.common.batchEnable'");
    expect(source).toContain("$t('operations.common.batchDisable'");
    expect(source).toContain("$t('operations.common.batchDelete'");
    expect(source).toContain('<a-popconfirm');
  });

  it('uses real row selection and shared actions on ordinary management tables', () => {
    const expectedViews = [
      'views/agent-manager/configuration/index.vue',
      'views/agent-manager/environments/index.vue',
      'views/agent-manager/nodes/index.vue',
      'views/cms/article/index.vue',
      'views/cms/docs/index.vue',
      'views/config-center/config/index.vue',
      'views/dev/gen/index.vue',
      'views/dev/gen/modules/history-list.vue',
      'views/member/group/index.vue',
      'views/member/level/index.vue',
      'views/member/list/index.vue',
      'views/member/menu/index.vue',
      'views/member/notice/index.vue',
      'views/monitor/alert-rule/index.vue',
      'views/notification-center/sms-template.vue',
      'views/notification-center/sms-variable.vue',
      'views/system/attachment/index.vue',
      'views/system/cron/index.vue',
      'views/system/cron/log-drawer.vue',
      'views/system/dict/data.vue',
      'views/system/dict/index.vue',
      'views/system/login-log/index.vue',
      'views/system/menu/index.vue',
      'views/notification-center/publish.vue',
      'views/system/oper-log/index.vue',
      'views/system/post/index.vue',
      'views/system/role/index.vue',
      'views/system/user/index.vue',
      'views/task-center/alerts/rules-panel.vue',
      'views/task-center/configuration/index.vue',
      'views/task-center/jobs/index.vue',
      'views/tenant/package/index.vue',
    ];

    for (const path of expectedViews) {
      const source = readSource(path);
      expect(source, `${path}: batch bar`).toContain('<TableBatchActions');
      expect(source, `${path}: selection`).toContain(':row-selection=');
    }
  });

  it('does not expose generic batch actions on trees, readonly, detail, or state-machine tables', () => {
    for (const path of [
      'views/agent-manager/diagnostics/index.vue',
      'views/config-center/releases/index.vue',
      'views/member/balance-log/index.vue',
      'views/member/checkin/index.vue',
      'views/member/login-log/index.vue',
      'views/member/points-log/index.vue',
      'views/monitor/alert-incident/index.vue',
      'views/monitor/online/index.vue',
      'views/monitor/overview/index.vue',
      'views/monitor/request/index.vue',
      'views/monitor/server/index.vue',
      'views/notification-center/sms-log.vue',
      'views/system/data-export/index.vue',
      'views/system/dept/index.vue',
      'views/system/dept/employees.vue',
      'views/system/export-task/index.vue',
      'views/system/queue/index.vue',
      'views/task-center/alerts/events-panel.vue',
      'views/task-center/executions/index.vue',
      'views/tenant/backup/index.vue',
      'views/tenant/commerce/index.vue',
      'views/tenant/list/index.vue',
    ]) {
      expect(readSource(path), path).not.toContain('<TableBatchActions');
    }
  });
  // 单条删除或清空后，已经不存在的行不能留在勾选里，否则之后的批量操作会带上它们整批失败。
  it('clears the batch selection after deleting a single row', () => {
    const views = {
      'views/system/attachment/index.vue': 'deleteAttachmentApi([record.id])',
      'views/system/cron/index.vue': 'deleteCronApi([record.id])',
      'views/system/dict/data.vue': 'deleteDictDataApi([record.id])',
      'views/system/dict/index.vue': 'deleteDictTypeApi([record.id])',
      'views/system/login-log/index.vue': 'deleteLoginLogApi([record.id])',
      'views/system/menu/index.vue': 'deleteMenuApi([record.id])',
      'views/system/oper-log/index.vue': 'deleteOperLogApi([record.id])',
      'views/system/post/index.vue': 'deletePostApi([record.id])',
      'views/system/role/index.vue': 'deleteRoleApi([record.id])',
      'views/system/user/index.vue': 'deleteUserApi([record.id])',
    };
    for (const [path, call] of Object.entries(views)) {
      const source = readSource(path);
      const after = source.slice(
        source.indexOf(call),
        source.indexOf('loadData()', source.indexOf(call)),
      );
      expect(after, path).toContain('clearBatchSelection()');
    }
  });
});
