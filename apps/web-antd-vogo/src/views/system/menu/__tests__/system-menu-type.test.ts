import type { MenuApi } from '#/api/system/menu';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import MenuEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/menu', () => ({
  createMenuApi: api.edit,
  updateMenuApi: api.edit,
  getMenuListApi: api.list,
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountEdit(record: MenuApi.Item) {
  const host = document.createElement('div');
  document.body.append(host);
  // 弹窗在 open 由关到开时才加载记录，与页面里的用法一致。
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(MenuEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record,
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

const button: MenuApi.Item = {
  createdAt: '',
  createdBy: '',
  createdByName: '',
  iframeSrc: '',
  keepAlive: false,
  link: '',
  platformOnly: false,
  tenantBaseline: false,
  updatedAt: '',
  updatedBy: '',
  updatedByName: '',
  affixTab: false,
  authCode: 'system:user:add',
  component: '',
  hideInMenu: false,
  icon: '',
  id: '2011',
  name: 'UserAdd',
  path: '',
  pid: '201',
  redirect: '',
  remark: '',
  sort: 1,
  status: 2,
  title: '新增用户',
  type: 3,
};

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('system menu type', () => {
  it('treats type 3 as a permission button', async () => {
    api.list.mockResolvedValue([]);
    await mountEdit(button);
    const labels = [...document.querySelectorAll('.ant-form-item-label label')].map(
      (label) => label.textContent,
    );
    expect(labels).toContain('system.texts.permissionIdentifier');
    expect(labels).not.toContain('system.texts.routePath');
    const checked = document.querySelector('.ant-radio-wrapper-checked')?.textContent;
    expect(checked).toBe('system.texts.button');
  });

  it('submits the server menu type and status values', async () => {
    api.list.mockResolvedValue([]);
    api.edit.mockResolvedValue({});
    await mountEdit(button);
    [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')].at(-1)!.click();
    await flush();
    expect(api.edit).toHaveBeenCalledWith(expect.objectContaining({ status: 2, type: 3 }));
  });

  it('offers directory, menu and button as 1, 2 and 3', async () => {
    api.list.mockResolvedValue([]);
    await mountEdit({ ...button, type: 1 });
    expect(document.querySelector('.ant-radio-wrapper-checked')?.textContent).toBe(
      'system.texts.directory',
    );
  });
});

describe('system menu edit reopening', () => {
  it('starts a new menu empty even when the menu tree fails to load', async () => {
    const host = document.createElement('div');
    document.body.append(host);
    const open = ref(false);
    const record = ref<MenuApi.Item | undefined>(button);
    const app = createApp({
      render: () =>
        h(MenuEdit, {
          'onUpdate:open': (value: boolean) => (open.value = value),
          open: open.value,
          record: record.value,
        }),
    });
    app.use(Antd);
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    api.list.mockResolvedValue([]);
    open.value = true;
    await flush();
    const firstValues = [
      ...document.querySelectorAll<HTMLInputElement>('.ant-modal input, .ant-drawer input'),
    ].map((input) => input.value);
    expect(firstValues).toContain('system:user:add');
    open.value = false;
    await flush();

    // 菜单树加载失败（请求拦截器负责提示）：表单仍按「新增」重置，不能留着上一条记录的标题和 id。
    api.list.mockRejectedValue(new Error('network'));
    record.value = undefined;
    open.value = true;
    await flush();

    const titles = [
      ...document.querySelectorAll<HTMLInputElement>('.ant-modal input, .ant-drawer input'),
    ].map((input) => input.value);
    expect(titles).not.toContain('新增用户');
    expect(titles).not.toContain('system:user:add');
  });
});
