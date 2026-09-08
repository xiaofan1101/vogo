import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { computed } from 'vue';

import { i18n } from '@vben/locales';

import { describe, expect, it } from 'vitest';

function source(relativePath: string) {
  return readFileSync(
    join(process.cwd(), 'apps/web-antd-vogo/src/views/__tests__', relativePath),
    'utf8',
  );
}

const routeModules = [
  'cms',
  'config-center',
  'dashboard',
  'dev',
  'member',
  'monitor',
  'notification-center',
  'system',
  'task-center',
  'agent-manager',
  'tenant',
  'vben',
];

describe('navigation localization', () => {
  it('stores locale keys in route metadata so an open page updates immediately', () => {
    for (const moduleName of routeModules) {
      const routeSource = source(`../../router/routes/modules/${moduleName}.ts`);
      expect(routeSource).not.toMatch(/[\u3400-\u9fff]/u);
      expect(routeSource).not.toContain('title: $t(');
      for (const [, key] of routeSource.matchAll(/title:\s*['"](navigation\.[^'"]+)['"]/g)) {
        expect(key).toMatch(/^navigation\.[A-Za-z][A-Za-z0-9]*$/);
      }
    }
  });

  it('keeps Chinese and English navigation keys aligned', () => {
    const zh = JSON.parse(source('../../locales/langs/zh-CN/navigation.json'));
    const en = JSON.parse(source('../../locales/langs/en-US/navigation.json'));
    expect(Object.keys(en).sort()).toEqual(Object.keys(zh).sort());
    expect(Object.values(en).join('')).not.toMatch(/[\u3400-\u9fff]/u);
  });

  it('covers every built-in menu and permission seeded by the server', () => {
    const sql = readFileSync(join(process.cwd(), 'apps/server/manifest/sql/shared.sql'), 'utf8');
    const seedBlock = sql
      .split('-- seed: shared.admin_menu')[1]
      ?.split('-- seed: shared.admin_post')[0];
    expect(seedBlock).toBeTruthy();

    const names = [
      ...(seedBlock ?? '').matchAll(
        /^\s*\(\d+,\s*'default',\s*\d+,\s*\d+,\s*'[^']*',\s*'([^']+)',\s*'[^']*'/gm,
      ),
    ]
      .map((match) => match[1])
      .filter((name): name is string => Boolean(name));
    const zh = JSON.parse(source('../../locales/langs/zh-CN/navigation.json'));
    const en = JSON.parse(source('../../locales/langs/en-US/navigation.json'));

    expect(names).toHaveLength(294);
    expect(new Set(names).size).toBe(names.length);
    for (const name of names) {
      expect(zh[name], `zh-CN navigation.${name}`).toBeTruthy();
      expect(en[name], `en-US navigation.${name}`).toBeTruthy();
      expect(en[name], `en-US navigation.${name}`).not.toMatch(/[\u3400-\u9fff]/u);
    }
    expect(en.UserDelete).toBe('Delete User');
    expect(en.JobCenterAlertManage).toBe('Manage Alert Rules and Failed Retries');
    expect(zh.AgentManager).toBe('Agent中心');
    expect(en.AgentManager).toBe('Agent Center');
    expect(zh.AgentNodes).toBe('Agent管理');
    expect(en.AgentNodes).toBe('Agent Management');
  });

  it('localizes built-in titles reactively and preserves custom menu titles', async () => {
    const { getBuiltInMenuLocaleKey, localizeBuiltInMenuTitle } =
      await import('../../utils/navigation');
    const previousLocale = i18n.global.locale.value;
    const previousEn = i18n.global.getLocaleMessage('en-US');
    const previousZh = i18n.global.getLocaleMessage('zh-CN');
    const zh = JSON.parse(source('../../locales/langs/zh-CN/navigation.json'));
    const en = JSON.parse(source('../../locales/langs/en-US/navigation.json'));

    try {
      i18n.global.setLocaleMessage('zh-CN', { navigation: zh });
      i18n.global.setLocaleMessage('en-US', { navigation: en });
      expect(getBuiltInMenuLocaleKey('UserDelete')).toBe('navigation.UserDelete');
      expect(getBuiltInMenuLocaleKey('CustomReport')).toBeUndefined();

      const builtInTitle = computed(() =>
        localizeBuiltInMenuTitle({ name: 'UserDelete', title: '删除用户' }),
      );
      i18n.global.locale.value = 'zh-CN';
      expect(builtInTitle.value).toBe('删除用户');
      i18n.global.locale.value = 'en-US';
      expect(builtInTitle.value).toBe('Delete User');
      expect(localizeBuiltInMenuTitle({ name: 'CustomReport', title: '客户自定义报表' })).toBe(
        '客户自定义报表',
      );
    } finally {
      i18n.global.setLocaleMessage('en-US', previousEn);
      i18n.global.setLocaleMessage('zh-CN', previousZh);
      i18n.global.locale.value = previousLocale;
    }
  });

  it('maps known backend menu names to locale keys without rewriting custom titles', () => {
    const access = source('../../router/access.ts');
    expect(access).toContain('localizeBuiltInMenuRoutes(await getAllMenusApi())');
  });

  it('localizes every system menu presentation from the raw menu name', () => {
    const menuList = source('../system/menu/index.vue');
    const menuEdit = source('../system/menu/edit.vue');
    const roleEdit = source('../system/role/function-permissions.vue');
    const packageEdit = source('../tenant/package/edit.vue');

    expect(menuList).toContain('localizeBuiltInMenuTitle(record)');
    expect(menuEdit).toContain('title: localizeBuiltInMenuTitle(item)');
    expect(roleEdit).toContain('localizeBuiltInMenuTitle(item)');
    expect(packageEdit).toContain('title: localizeBuiltInMenuTitle(item)');
    expect(menuEdit).toContain("const menuTree = computed<TreeSelectProps['treeData']>");
    expect(roleEdit).toContain('const modules = computed(');
    expect(packageEdit).toContain('const menuTreeData = computed(');
  });
});
