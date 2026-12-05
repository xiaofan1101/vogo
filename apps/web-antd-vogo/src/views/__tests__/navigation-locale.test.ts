import { readFileSync } from 'node:fs';
import { join } from 'node:path';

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

  it('defines every navigation key used by frontend routes and pages in both languages', () => {
    const zh = JSON.parse(source('../../locales/langs/zh-CN/navigation.json'));
    const en = JSON.parse(source('../../locales/langs/en-US/navigation.json'));
    const files = [
      ...routeModules.map((name) => `../../router/routes/modules/${name}.ts`),
      '../notification-center/publish.vue',
      '../config-center/instances/index.vue',
      '../config-center/config/index.vue',
      '../system/gallery/index.vue',
      '../system/storage-config/index.vue',
      '../system/config/index.vue',
    ];
    for (const file of files) {
      for (const [, name] of source(file).matchAll(/navigation\.([A-Za-z][A-Za-z0-9]*)/g)) {
        expect(zh[name ?? ''], `${file}: zh-CN navigation.${name}`).toBeTruthy();
        expect(en[name ?? ''], `${file}: en-US navigation.${name}`).toBeTruthy();
      }
    }
  });

  // 内置菜单标题由后端按界面语言返回（翻译表 menu.titles.<菜单名>，后端测试对照初始化 SQL 检查覆盖），前端不再按菜单名翻译。
  it('shows the menu titles returned by the server without translating them again', () => {
    const access = source('../../router/access.ts');
    expect(access).toContain('withNotificationCenterLanding(await getAllMenusApi())');
    expect(source('../system/menu/index.vue')).toContain('{{ record.title }}');
    expect(source('../system/menu/edit.vue')).toContain('title: item.title,');
    expect(source('../system/role/function-permissions.vue')).toContain(
      'const title = (item: RoleApi.PermissionMenu) => item.title;',
    );
    expect(source('../tenant/package/edit.vue')).toContain(
      'buildPackageMenuTree(allMenuList.value)',
    );
    for (const file of [
      '../../router/access.ts',
      '../system/menu/index.vue',
      '../system/menu/edit.vue',
      '../system/role/edit.vue',
      '../system/role/function-permissions.vue',
      '../system/role/field-resource-titles.ts',
      '../system/subscription/index.vue',
      '../tenant/package/edit.vue',
    ]) {
      expect(source(file), file).not.toContain('utils/navigation');
    }
  });
});
