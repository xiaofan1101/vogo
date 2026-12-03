import type { MenuApi } from '#/api/system/menu';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import MenuEdit from '../system/menu/edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/utils/navigation', () => ({ localizeBuiltInMenuTitle: (item: any) => item.title }));
vi.mock('#/api/system/menu', () => ({ editMenuApi: api.edit, getMenuListApi: api.list }));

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
    [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-footer button')].at(-1)!.click();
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
