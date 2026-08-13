import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('agent manager architecture contract', () => {
  it('uses a dedicated generic connection API and route', () => {
    expect(source('src/api/agent-manager/index.ts')).toContain('/admin/agent-manager/connections');
    const route = source('src/router/routes/modules/agent-manager.ts');
    expect(route).toContain("path: '/agent-manager'");
    expect(route).toContain('#/views/agent-manager/index.vue');
  });

  it('renders independent control, task, report, and log channels', () => {
    const page = source('src/views/agent-manager/index.vue');
    for (const channel of ['control', 'task', 'report', 'log']) {
      expect(page).toContain(`'${channel}'`);
    }
    expect(page).toContain('agent-manager:connection:list');
    expect(page).toContain('`${item.agentType}:${item.agentId}`');
    expect(page).toContain(':row-key="connectionRowKey"');
  });

  it('keeps the Chinese and English catalogs complete', () => {
    const zh = JSON.parse(source('src/locales/langs/zh-CN/agent-manager.json'));
    const en = JSON.parse(source('src/locales/langs/en-US/agent-manager.json'));
    expect(Object.keys(zh).sort()).toEqual(Object.keys(en).sort());
    expect(en.title).toBe('Agent Management');
  });
});
