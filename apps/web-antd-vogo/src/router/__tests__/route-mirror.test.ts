import type { RouteRecordRaw } from 'vue-router';

import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const modulesDir = join(appRoot, 'router/routes/modules');
// vben.ts 是前端自己声明的个人中心、站内信，后端没有对应菜单。
const FRONTEND_ONLY_MODULES = new Set(['vben.ts']);

// 后端菜单种子的一行里 name、标题编码 menu.seed.<name>、path 依次相邻。
const menuPaths = new Map(
  [
    ...readFileSync(join(process.cwd(), 'apps/server/manifest/sql/shared.sql'), 'utf8').matchAll(
      /'([A-Za-z]+)',\s*'menu\.seed\.\1',\s*'([^']*)'/g,
    ),
  ].map(([, name, path]) => [name ?? '', path ?? '']),
);

const moduleFiles = readdirSync(modulesDir).filter(
  (file) => file.endsWith('.ts') && !FRONTEND_ONLY_MODULES.has(file),
);
const routeModules = import.meta.glob<{ default: RouteRecordRaw[] }>('../routes/modules/*.ts', {
  eager: true,
});

function flatten(routes: RouteRecordRaw[]): RouteRecordRaw[] {
  return routes.flatMap((route) => [route, ...flatten(route.children ?? [])]);
}

// 路由镜像里同一个对象的 name 和页面组件，两种书写顺序都认。
function routeComponents(source: string) {
  const pairs = [
    ...[...source.matchAll(/name: '(\w+)'[^{}]*?import\('#\/views\/([^']+)'\)/g)].map(
      ([, name, view]) => [name, view],
    ),
    ...[...source.matchAll(/import\('#\/views\/([^']+)'\)[^{}]*?name: '(\w+)'/g)].map(
      ([, view, name]) => [name, view],
    ),
  ];
  return pairs.map(([name, view]) => ({ name: name ?? '', view: view ?? '' }));
}

// 前端路由镜像要和后端菜单一致：后端菜单生成的路由靠 name 找到镜像里的标题、图标，
// keep-alive 按组件的 defineOptions name 缓存页面，三者不一致时切换标签页会丢失页面状态。
describe('route mirror', () => {
  it('names every mirrored route after a backend menu with the same path', () => {
    const mismatched: string[] = [];
    for (const file of moduleFiles) {
      const routes = routeModules[`../routes/modules/${file}`]?.default ?? [];
      for (const route of flatten(routes)) {
        const name = String(route.name ?? '');
        if (menuPaths.get(name) !== route.path) {
          mismatched.push(`${file}: ${name} ${route.path} (menu path: ${menuPaths.get(name)})`);
        }
      }
    }

    expect(menuPaths.size).toBeGreaterThan(0);
    expect(mismatched).toEqual([]);
  });

  it('names each page component after the only route that shows it', () => {
    const routesByView = new Map<string, string[]>();
    for (const file of moduleFiles) {
      for (const { name, view } of routeComponents(readFileSync(join(modulesDir, file), 'utf8'))) {
        routesByView.set(view, [...(routesByView.get(view) ?? []), name]);
      }
    }

    const mismatched: string[] = [];
    for (const [view, names] of routesByView) {
      // 一个页面组件挂在多个路由上时（如开放接口的接口和令牌），只能叫其中一个名字。
      if (names.length !== 1) continue;
      const source = readFileSync(join(appRoot, 'views', view), 'utf8');
      const declared = source.match(/defineOptions\(\{\s*name: '(\w+)'/)?.[1];
      if (declared !== names[0]) mismatched.push(`${view}: ${declared} (route: ${names[0]})`);
    }

    expect(routesByView.size).toBeGreaterThan(0);
    expect(mismatched).toEqual([]);
  });
});
