import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const systemViews = join(process.cwd(), 'apps/web-antd-vogo/src/views/system');

/** 返回模板里所有指定组件的开始标签。 */
function openingTags(source: string, component: string) {
  return [...source.matchAll(new RegExp(`<${component}\\b[^>]*>`, 'g'))].map((match) => match[0]);
}

/** 找到点击处理函数为 handler 的按钮开始标签。 */
function buttonsFor(source: string, handler: string) {
  return openingTags(source, 'a-button').filter((tag) =>
    new RegExp(`@click(\\.stop)?="${handler}\\b`).test(tag),
  );
}

// 每个页面里会修改数据的按钮及其后端要求的权限码。
const expectations: Record<string, Record<string, string>> = {
  'cron/index.vue': {
    TableStatusSwitch: 'system:cron:status',
    handleAdd: 'system:cron:add',
    handleDelete: 'system:cron:delete',
    handleEdit: 'system:cron:edit',
    handleRun: 'system:cron:run',
  },
  'dept/index.vue': {
    TableStatusSwitch: 'system:dept:edit',
    addChild: 'system:dept:add',
    handleAdd: 'system:dept:add',
    handleDelete: 'system:dept:delete',
    handleEdit: 'system:dept:edit',
  },
  'dict/data.vue': {
    TableStatusSwitch: 'system:dict-data:status',
    handleAdd: 'system:dict-data:add',
    handleDelete: 'system:dict-data:delete',
    handleEdit: 'system:dict-data:edit',
  },
  'dict/index.vue': {
    TableStatusSwitch: 'system:dict-type:status',
    handleAdd: 'system:dict-type:add',
    handleDelete: 'system:dict-type:delete',
    handleEdit: 'system:dict-type:edit',
    handleExport: 'system:dict-type:export',
  },
  'menu/index.vue': {
    TableStatusSwitch: 'system:menu:edit',
    handleAdd: 'system:menu:add',
    handleDelete: 'system:menu:delete',
    handleEdit: 'system:menu:edit',
  },
  'post/index.vue': {
    TableStatusSwitch: 'system:post:edit',
    handleAdd: 'system:post:add',
    handleDelete: 'system:post:delete',
    handleEdit: 'system:post:edit',
  },
  'role/index.vue': {
    TableStatusSwitch: 'system:role:edit',
    handleAdd: 'system:role:add',
    handleCopy: 'system:role:add',
    handleDelete: 'system:role:delete',
    handleEdit: 'system:role:edit',
  },
  'config/index.vue': { saveAllGroups: 'system:config:edit' },
  'data-export/index.vue': {
    download: 'system:data-export:download',
    handleCreate: 'system:data-export:create',
  },
  'attachment/index.vue': {
    handleBatchDownload: 'system:attachment:list',
    handleDelete: 'system:attachment:delete',
    handleRename: 'system:attachment:rename',
  },
};

describe('system management button access', () => {
  for (const [file, actions] of Object.entries(expectations)) {
    it(`guards every mutating action in ${file}`, () => {
      const source = readFileSync(join(systemViews, file), 'utf8');
      for (const [action, code] of Object.entries(actions)) {
        const tags =
          action === 'TableStatusSwitch'
            ? openingTags(source, 'TableStatusSwitch')
            : buttonsFor(source, action);
        expect(tags.length, `${file} ${action}`).toBeGreaterThan(0);
        for (const tag of tags) {
          expect(tag, `${file} ${action}`).toContain(`v-access:code="'${code}'"`);
        }
      }
    });
  }

  it('offers identity source deletion only to managers on disabled sources', () => {
    const source = readFileSync(join(systemViews, 'identity-source/index.vue'), 'utf8');
    const [button] = buttonsFor(source, 'removeSource');
    expect(button).toContain(`v-if="can('manage') && record.status !== 1"`);
  });

  it('requires both the export task and the user export permission', () => {
    const source = readFileSync(join(systemViews, 'user/index.vue'), 'utf8');
    const [exportButton] = buttonsFor(source, 'handleExport');
    expect(exportButton).toContain('v-if="canExportUsers"');
    expect(source).toMatch(
      /canExportUsers = computed\(\s*\(\) =>\s*hasAccessByCodes\(\['system:export:create'\]\) &&\s*hasAccessByCodes\(\['system:user:export'\]\),?\s*\)/,
    );
  });
});
