import type { MenuApi } from '#/api/system/menu';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantPackageEdit from '../edit.vue';

const api = vi.hoisted(() => ({ menus: vi.fn() }));
// 前端翻译过的文字带上标记，再翻译一次后端返回的标题就能看出来。
vi.mock('#/locales', () => ({ $t: (key: string) => `translated:${key}` }));
vi.mock('#/api/system/menu', () => ({ getMenuListApi: api.menus }));
vi.mock('#/api/tenant/package', () => ({
  createTenantPackageApi: vi.fn(),
  updateTenantPackageApi: vi.fn(),
  getTenantPackageDetailApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 弹窗在 open 由关到开时才加载菜单，与套餐列表里的用法一致。
async function openEditor() {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantPackageEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
}

function menu(id: string, title: string, children?: MenuApi.Item[]) {
  return { children, id, platformOnly: false, tenantBaseline: false, title } as MenuApi.Item;
}

function treeTitles() {
  return [...document.querySelectorAll('.ant-drawer .ant-tree-title')].map((title) =>
    title.textContent?.trim(),
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('tenant package menu permissions', () => {
  it('lists the menus by the titles returned by the server', async () => {
    api.menus.mockResolvedValue([menu('2', '系统管理', [menu('201', '用户管理')])]);
    await openEditor();

    for (const switcher of document.querySelectorAll<HTMLElement>(
      '.ant-drawer .ant-tree-switcher_close',
    )) {
      switcher.click();
    }
    await flush();
    expect(treeTitles()).toEqual(['系统管理', '用户管理']);
  });
});
