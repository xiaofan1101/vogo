import type { Slots } from 'vue';

import type { MenuApi } from '#/api/system/menu';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import MenuManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
// 前端翻译过的文字带上标记，再翻译一次后端返回的标题就能看出来。
vi.mock('#/locales', () => ({ $t: (key: string) => `translated:${key}` }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/system/menu', () => ({
  deleteMenuApi: vi.fn(),
  createMenuApi: vi.fn(),
  updateMenuApi: vi.fn(),
  getMenuListApi: api.list,
  setMenuStatusApi: vi.fn(),
  sortMenuApi: vi.fn(),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(MenuManagement) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function menu(overrides: Partial<MenuApi.Item>): MenuApi.Item {
  return {
    affixTab: false,
    authCode: '',
    component: '',
    createdAt: '',
    createdBy: '',
    createdByName: '',
    hideInMenu: false,
    icon: '',
    id: '',
    iframeSrc: '',
    keepAlive: false,
    link: '',
    name: '',
    path: '',
    pid: '0',
    platformOnly: false,
    redirect: '',
    remark: '',
    sort: 1,
    status: 1,
    tenantBaseline: false,
    title: '',
    type: 1,
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
    ...overrides,
  };
}

function titleCells() {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  const column = headers.indexOf('translated:system.texts.menuTitle');
  return [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map((row) =>
    row.children[column]?.textContent?.trim(),
  );
}

function clickButton(text: string) {
  [...document.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === text)!
    .click();
}

async function expandFirstRow() {
  document.querySelector<HTMLButtonElement>('.ant-table-tbody .ant-table-row-expand-icon')!.click();
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('menu titles from the server', () => {
  it('shows the server titles in the menu list and as the parent menu when editing', async () => {
    api.list.mockResolvedValue([
      menu({
        children: [menu({ id: '201', name: 'SystemUser', pid: '2', title: '用户管理', type: 2 })],
        id: '2',
        name: 'System',
        title: '系统管理',
      }),
    ]);
    await mountPage();
    await expandFirstRow();
    expect(titleCells()).toEqual(['系统管理', '用户管理']);

    const userRow = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].find(
      (row) => row.textContent?.includes('用户管理'),
    )!;
    [...userRow.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'translated:system.texts.edit')!
      .click();
    await flush();
    const parent = document.querySelector('.ant-drawer .ant-select-selection-item');
    expect(parent?.textContent).toBe('系统管理');
  });
});

describe('menu tree', () => {
  function menuTree() {
    return [
      menu({
        children: [
          menu({
            children: [
              menu({ id: '20101', name: 'SystemUserAdd', pid: '201', title: '新增用户', type: 3 }),
            ],
            id: '201',
            name: 'SystemUser',
            pid: '2',
            title: '用户管理',
            type: 2,
          }),
        ],
        id: '2',
        name: 'System',
        title: '系统管理',
      }),
    ];
  }

  it('starts with every menu collapsed', async () => {
    api.list.mockResolvedValue(menuTree());
    await mountPage();
    expect(titleCells()).toEqual(['系统管理']);

    await expandFirstRow();

    expect(titleCells()).toEqual(['系统管理', '用户管理']);
  });

  it('expands the matching branches on a keyword search and collapses them on reset', async () => {
    api.list.mockResolvedValue(menuTree());
    await mountPage();
    const keyword = document.querySelector<HTMLInputElement>(
      'input[placeholder="translated:listFilter.menuKeyword"]',
    )!;
    keyword.value = '新增';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    clickButton('translated:common.search');
    await flush();
    expect(titleCells()).toEqual(['系统管理', '用户管理', '新增用户']);

    clickButton('translated:common.reset');
    await flush();
    expect(titleCells()).toEqual(['系统管理']);
  });
});
