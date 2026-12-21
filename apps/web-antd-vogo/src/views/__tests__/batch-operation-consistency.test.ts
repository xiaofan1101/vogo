import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

import { describe, expect, it } from 'vitest';

const monorepoAppRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const appRoot = existsSync(monorepoAppRoot) ? monorepoAppRoot : join(process.cwd(), 'src');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

function listVueFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return entry.name === '__tests__' ? [] : listVueFiles(path);
    return entry.name.endsWith('.vue') ? [path] : [];
  });
}

const BATCH_SELECTION_CALL = /useTableBatchSelection[<(]/;
const BATCH_SELECTION_BLOCK =
  /const \{([^}]*)\}\s*=\s*useTableBatchSelection(?:<[^>]*>)?\(\{([\s\S]*?)\n\s*\}\);/g;

function scriptOf(source: string) {
  return source.slice(0, source.indexOf('</script>'));
}

// deleteRequest 选项里用到的删除接口，就是这张表批量删除和单条删除共用的接口。
function deleteApisOf(options: string) {
  const start = options.indexOf('deleteRequest:');
  if (start === -1) return [];
  const value = options.slice(start + 'deleteRequest:'.length);
  const next = value.search(/\n\s+\w+:/);
  return [...(next === -1 ? value : value.slice(0, next)).matchAll(/\b(\w+Api)\b/g)].map(
    (match) => match[1]!,
  );
}

function batchTables(source: string) {
  return [...scriptOf(source).matchAll(BATCH_SELECTION_BLOCK)].map(([, fields, options]) => ({
    clear: fields!.match(/\bclearSelection(?::\s*(\w+))?/)?.[1] ?? 'clearSelection',
    deleteApis: deleteApisOf(options!),
  }));
}

// 单条删除：在批量勾选的选项之外调用同一张表的删除接口；body 是从这次调用到所在顶层函数结束的代码。
function singleDeletes(source: string) {
  const rest = scriptOf(source).replaceAll(BATCH_SELECTION_BLOCK, '');
  return batchTables(source).flatMap(({ clear, deleteApis }) =>
    deleteApis.flatMap((api) =>
      [...rest.matchAll(new RegExp(String.raw`\b${api}\(`, 'g'))].map(({ index }) => {
        const end = rest.indexOf('\n}', index);
        return { api, body: rest.slice(index, end === -1 ? undefined : end), clear };
      }),
    ),
  );
}

// 批量操作栏本身的行为见 components/__tests__/table-batch-actions.test.ts。
describe('table batch operation consistency', () => {
  it('uses real row selection and shared actions on ordinary management tables', () => {
    const expectedViews = [
      'views/_core/inbox/index.vue',
      'views/system/queue/index.vue',
      'views/tenant/commerce/index.vue',
      'views/tenant/list/index.vue',
      'views/system/role/members.vue',
      'views/system/cron/log-drawer.vue',
      'views/system/export-task/index.vue',
      'views/notification-center/templates.vue',
      'views/system/log-forward/index.vue',
      'views/task-center/alerts/events-panel.vue',
      'views/notification-center/index.vue',
      'views/monitor/alert-incident/index.vue',
      'views/agent-manager/configuration/index.vue',
      'views/agent-manager/environments/index.vue',
      'views/agent-manager/nodes/index.vue',
      'views/cms/article/index.vue',
      'views/cms/docs/document-list.vue',
      'views/config-center/config/index.vue',
      'views/dev/gen/index.vue',
      'views/member/group/index.vue',
      'views/member/level/index.vue',
      'views/member/list/index.vue',
      'views/member/menu/index.vue',
      'views/member/notice/index.vue',
      'views/monitor/alert-rule/index.vue',
      'views/notification-center/sms-template.vue',
      'views/system/attachment/index.vue',
      'views/system/cron/index.vue',
      'views/system/dict/data.vue',
      'views/system/dict/index.vue',
      'views/system/menu/index.vue',
      'views/notification-center/publish.vue',
      'views/system/post/index.vue',
      'views/system/role/index.vue',
      'views/system/user/index.vue',
      'views/task-center/alerts/rules-panel.vue',
      'views/task-center/configuration/index.vue',
      'views/task-center/jobs/index.vue',
      'views/tenant/package/index.vue',
      'views/api-management/apis/index.vue',
      'views/api-management/apps/index.vue',
      'views/security/online/index.vue',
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
      'views/config-center/instances/index.vue',
      'views/system/subscription/index.vue',
      'views/system/post/members.vue',
      'views/system/config/changes.vue',
      'views/config-center/releases/index.vue',
      'views/api-management/call-logs/index.vue',
      'views/member/balance-log/index.vue',
      'views/member/checkin/index.vue',
      'views/member/login-log/index.vue',
      'views/member/points-log/index.vue',
      'views/flow-center/components/instance-list.vue',
      'views/monitor/overview/index.vue',
      'views/monitor/request/index.vue',
      'views/monitor/server/index.vue',
      'views/notification-center/sms-log.vue',
      'views/system/data-export/index.vue',
      'views/system/dept/employees.vue',
      'views/security/login-log/index.vue',
      'views/security/oper-log/index.vue',
      'views/task-center/executions/index.vue',
      'views/tenant/backup/index.vue',
    ]) {
      // 导出专用的选择计数可以复用批量栏，不能提供修改状态或删除等写操作。
      expect(scriptOf(readSource(path)), path).not.toMatch(BATCH_SELECTION_CALL);
    }
  });
  // 单条删除后，已经不存在的行不能留在勾选里，否则之后的批量操作会带上它们整批失败。
  // 挂载页面的行为测试见 views/system/post/__tests__/post-single-delete-selection.test.ts 等；
  // 这里找出全部用了 useTableBatchSelection 又有单条删除的页面，检查删除成功后都清空了对应表格的勾选。
  it('clears the batch selection after deleting a single row', () => {
    const pages = listVueFiles(join(appRoot, 'views'))
      .map((file) => ({ path: relative(appRoot, file), source: readFileSync(file, 'utf8') }))
      .filter(({ source }) => BATCH_SELECTION_CALL.test(source));
    for (const { path, source } of pages) {
      expect(batchTables(source), `${path}: parsed batch tables`).toHaveLength(
        source.match(new RegExp(BATCH_SELECTION_CALL, 'g'))!.length,
      );
    }
    const deletes = pages.flatMap(({ path, source }) =>
      singleDeletes(source).map((item) => ({ ...item, path })),
    );
    expect(new Set(deletes.map(({ path }) => path)).size).toBeGreaterThan(0);

    const missing = deletes
      .filter(({ body, clear }) => !body.includes(`${clear}()`))
      .map(({ api, path }) => `${path}: ${api}`);
    expect(missing).toEqual([]);
  });
});
