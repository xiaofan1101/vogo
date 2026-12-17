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
  return openingTags(source, '(?:a-button|ListCreateButton)').filter((tag) =>
    new RegExp(`@click(\\.stop)?="${handler}\\b`).test(tag),
  );
}

// 将权限与同一行操作的处理函数配对，避免由页面上无关的同名权限误通过。
function rowActionsFor(source: string, handler: string) {
  return [...source.matchAll(/\{[^{}]*\brun:\s*\(\)\s*=>\s*(\w+)\b[^{}]*\}/g)]
    .filter((match) => match[1] === handler)
    .map((match) => match[0]);
}

// 每个页面里会修改数据的按钮及其后端要求的权限码。
const expectations: Record<string, Record<string, string>> = {
  'cron/index.vue': {
    TableStatusSwitch: 'system:cron:edit',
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
    TableStatusSwitch: 'system:dict-data:edit',
    handleAdd: 'system:dict-data:add',
    handleDelete: 'system:dict-data:delete',
    handleEdit: 'system:dict-data:edit',
  },
  'dict/index.vue': {
    TableStatusSwitch: 'system:dict-type:edit',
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
        const rows = rowActionsFor(source, action);
        for (const row of rows) expect(row, `${file} ${action}`).toContain(`access: '${code}'`);
        expect(tags.length + rows.length, `${file} ${action}`).toBeGreaterThan(0);
        for (const tag of tags) {
          expect(tag, `${file} ${action}`).toContain(`v-access:code="'${code}'"`);
        }
      }
    });
  }

  it('offers identity source deletion only to managers on disabled sources', () => {
    const source = readFileSync(join(systemViews, 'identity-source/index.vue'), 'utf8');
    const [button] = rowActionsFor(source, 'removeSource');
    expect(button).toContain("access: 'system:identity-source:manage'");
    expect(button).toContain('visible: record.status !== 1');
  });
});
