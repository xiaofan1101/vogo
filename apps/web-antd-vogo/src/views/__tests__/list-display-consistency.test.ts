import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

describe('list display consistency', () => {
  it('uses status instead of enabled status in system lists', () => {
    for (const path of ['views/system/user/index.vue', 'views/system/role/index.vue']) {
      const source = readSource(path);
      expect(source, path).toContain("$t('system.texts.status')");
      expect(source, path).not.toContain('system.texts.enabledStatus');
    }

    for (const path of ['locales/langs/en-US/system.json', 'locales/langs/zh-CN/system.json']) {
      expect(readSource(path), path).not.toContain('"enabledStatus"');
    }
  });

  it('shows sort for every sortable business table', () => {
    const expectedSortColumnCount: Record<string, number> = {
      'views/cms/article/index.vue': 1,
      'views/cms/block/index.vue': 1,
      'views/cms/category/index.vue': 1,
      'views/cms/docs/index.vue': 2,
      'views/cms/page/index.vue': 1,
      'views/config-center/config/index.vue': 1,
      'views/member/group/index.vue': 1,
      'views/member/level/index.vue': 1,
      'views/member/menu/index.vue': 1,
      'views/member/notice/index.vue': 1,
      'views/monitor/alert-rule/index.vue': 1,
      'views/system/app-config/components/app-config-table.vue': 1,
      'views/system/cron/index.vue': 1,
      'views/system/dept/index.vue': 1,
      'views/system/dict/data.vue': 1,
      'views/system/dict/index.vue': 1,
      'views/system/menu/index.vue': 1,
      'views/system/notice/index.vue': 1,
      'views/system/post/index.vue': 1,
      'views/system/role/index.vue': 1,
      'views/system/user/index.vue': 1,
      'views/tenant/list/index.vue': 1,
      'views/tenant/package/index.vue': 1,
    };

    for (const [path, expectedCount] of Object.entries(expectedSortColumnCount)) {
      const matches = readSource(path).match(/dataIndex:\s*['"]sort['"]/g) ?? [];
      expect(matches.length, path).toBe(expectedCount);
    }
  });

  it('keeps tenant list sort in its frontend contract', () => {
    const source = readSource('api/tenant/tenant.ts');
    const itemContract = source.match(/export interface Item \{[\s\S]*?\n  \}/)?.[0] ?? '';
    expect(itemContract).toContain('sort: number;');
  });
});
