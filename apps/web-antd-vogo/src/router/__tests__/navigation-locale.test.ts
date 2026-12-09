import type { GenerateMenuAndRoutesOptions, RouteRecordStringComponent } from '@vben/types';

import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ getAllMenus: vi.fn() }));
vi.mock('@vben/access', () => ({
  generateAccessible: async (_mode: string, options: GenerateMenuAndRoutesOptions) =>
    options.fetchMenuListAsync?.(),
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: { accessMode: 'backend' } } }));
vi.mock('ant-design-vue', () => ({ message: { loading: vi.fn() } }));
vi.mock('#/api', () => ({ getAllMenusApi: mocks.getAllMenus }));
vi.mock('#/layouts', () => ({ BasicLayout: {}, IFrameView: {} }));
// 前端翻译过的文字带上标记，再翻译一次后端返回的标题就能看出来。
vi.mock('#/locales', () => ({ $t: (key: string) => `translated:${key}` }));

import { generateAccess } from '../access';

const testsDir = join(process.cwd(), 'apps/web-antd-vogo/src/router/__tests__');
const modulesDir = join(testsDir, '../routes/modules');

function source(relativePath: string) {
  return readFileSync(join(testsDir, relativePath), 'utf8');
}

const routeModules = readdirSync(modulesDir)
  .filter((name) => name.endsWith('.ts'))
  .map((name) => name.replace(/\.ts$/, ''));

describe('navigation localization', () => {
  it('stores locale keys in route metadata so an open page updates immediately', () => {
    // 模块清单从目录自动列出，新加的路由模块也在检查范围内。
    expect(routeModules).toEqual(
      expect.arrayContaining(['api-management', 'dashboard', 'flow-center', 'system', 'vben']),
    );
    for (const moduleName of routeModules) {
      const routeSource = source(`../routes/modules/${moduleName}.ts`);
      expect(routeSource, moduleName).not.toMatch(/[㐀-鿿]/u);
      expect(routeSource, moduleName).not.toContain('title: $t(');
      for (const [, key] of routeSource.matchAll(/title:\s*['"](navigation\.[^'"]+)['"]/g)) {
        expect(key, moduleName).toMatch(/^navigation\.[A-Za-z][A-Za-z0-9]*$/);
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
  // 菜单管理、角色功能权限、租户套餐里的菜单树各自在页面旁的测试里验证。
  it('builds the sidebar from the menu titles returned by the server without translating them again', async () => {
    const serverMenus: RouteRecordStringComponent[] = [
      {
        children: [
          {
            component: '/system/user/index',
            meta: { title: '用户管理' },
            name: 'SystemUser',
            path: '/system/user',
          },
        ],
        component: 'BasicLayout',
        meta: { title: '系统管理' },
        name: 'System',
        path: '/system',
      },
    ];
    mocks.getAllMenus.mockResolvedValue(structuredClone(serverMenus));

    const menus = await generateAccess({
      router: createRouter({ history: createMemoryHistory(), routes: [] }),
      routes: [],
    });

    expect(mocks.getAllMenus).toHaveBeenCalledOnce();
    expect(menus).toEqual(serverMenus);
  });
});
