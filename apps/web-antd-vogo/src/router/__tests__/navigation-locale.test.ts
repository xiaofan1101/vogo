import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function source(relativePath: string) {
  return readFileSync(
    join(process.cwd(), 'apps/web-antd-vogo/src/router/__tests__', relativePath),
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
      const routeSource = source(`../routes/modules/${moduleName}.ts`);
      expect(routeSource).not.toMatch(/[\u3400-\u9fff]/u);
      expect(routeSource).not.toContain('title: $t(');
      for (const [, key] of routeSource.matchAll(/title:\s*['"](navigation\.[^'"]+)['"]/g)) {
        expect(key).toMatch(/^navigation\.[A-Za-z][A-Za-z0-9]*$/);
      }
    }
  });

  it('defines every navigation key used by frontend routes and pages in both languages', () => {
    const zh = JSON.parse(source('../../locales/langs/zh-CN/navigation.json'));
    const en = JSON.parse(source('../../locales/langs/en-US/navigation.json'));
    const files = [
      ...routeModules.map((name) => `../routes/modules/${name}.ts`),
      '../../views/notification-center/publish.vue',
      '../../views/config-center/instances/index.vue',
      '../../views/config-center/config/index.vue',
      '../../views/system/gallery/index.vue',
      '../../views/system/storage-config/index.vue',
      '../../views/system/config/index.vue',
    ];
    for (const file of files) {
      for (const [, name] of source(file).matchAll(/navigation\.([A-Za-z][A-Za-z0-9]*)/g)) {
        expect(zh[name ?? ''], `${file}: zh-CN navigation.${name}`).toBeTruthy();
        expect(en[name ?? ''], `${file}: en-US navigation.${name}`).toBeTruthy();
      }
    }
  });

  // 内置菜单标题由后端按界面语言返回（翻译表 menu.titles.<菜单名>，后端测试对照初始化 SQL 检查覆盖），前端直接显示。
  it('shows the menu titles returned by the server without translating them again', () => {
    const access = source('../access.ts');
    expect(access).toContain('withNotificationCenterLanding(await getAllMenusApi())');
    expect(source('../../views/system/menu/index.vue')).toContain('{{ record.title }}');
    expect(source('../../views/system/menu/edit.vue')).toContain('title: item.title,');
    expect(source('../../views/system/role/function-permissions.vue')).toContain(
      'const title = (item: RoleApi.PermissionMenu) => item.title;',
    );
    expect(source('../../views/tenant/package/edit.vue')).toContain(
      'buildPackageMenuTree(allMenuList.value)',
    );
  });
});
