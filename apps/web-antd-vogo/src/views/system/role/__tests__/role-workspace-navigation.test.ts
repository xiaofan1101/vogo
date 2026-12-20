import { createApp, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import apiLabels from '../../../../locales/langs/zh-CN/api-management.json';
import roleLabels from '../../../../locales/langs/zh-CN/role-permissions.json';
import RoleEdit from '../edit.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
// 状态标签和下拉读取字典选项，不计入工作台接口的请求次数。
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/composables/use-field-access', () => ({
  refreshFieldAccess: vi.fn().mockResolvedValue(undefined),
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string) => {
    let value: any = key.startsWith('api-management.') ? apiLabels : roleLabels;
    for (const part of key.split('.').slice(1)) value = value?.[part];
    return value || key;
  },
}));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 3; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
beforeEach(() => {
  mocks.post.mockReset().mockResolvedValue({});
  mocks.get.mockReset().mockResolvedValue({
    role: { id: '2', name: '管理员', code: 'admin', status: 1, dataScope: 1, isBuiltin: true },
    version: 'role-v1',
    catalogVersion: 'catalog-v1',
    canGrantAllData: true,
    menuIds: [],
    menus: [],
    fields: [],
    departments: [],
    apis: [],
  });
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  Modal.destroyAll();
  vi.restoreAllMocks();
  document.body.innerHTML = '';
});

async function mountWorkspace(initialOpen = true) {
  const errors: unknown[] = [];
  const open = ref(initialOpen);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', redirect: '/role' },
      {
        path: '/role',
        component: {
          render: () =>
            h(RoleEdit, {
              open: open.value,
              'onUpdate:open': (value: boolean) => {
                open.value = value;
              },
            }),
        },
      },
      { path: '/flow', component: { render: () => h('h1', '我的待办') } },
    ],
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RouterView) });
  app.config.errorHandler = (error) => errors.push(error);
  app.use(Antd).use(router);
  await router.push('/role');
  await router.isReady();
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  const button = (label: string, selector = 'button') =>
    [...document.body.querySelectorAll<HTMLButtonElement>(selector)].find(
      (el) => el.textContent?.replaceAll(/\s+/g, '') === label.replaceAll(/\s+/g, ''),
    )!;
  return { host, router, errors, button, open };
}

describe('role edit drawer', () => {
  it('does not request the permission workspace or block navigation while closed', async () => {
    const { router, errors } = await mountWorkspace(false);
    expect(errors).toEqual([]);
    expect(mocks.get).not.toHaveBeenCalled();
    expect(document.body.querySelector('.permission-workspace')).toBeNull();
    const confirm = vi.spyOn(Modal, 'confirm');
    await router.push('/flow');
    expect(router.currentRoute.value.path).toBe('/flow');
    expect(confirm).not.toHaveBeenCalled();
  });

  it('opens on the right with basic information and defers permission panels', async () => {
    const { errors } = await mountWorkspace();
    expect(errors).toEqual([]);
    expect(document.body.querySelector('.ant-drawer-right')).not.toBeNull();
    expect(document.body.querySelector('.workspace-tabs .active')?.textContent?.trim()).toBe(
      roleLabels.basic,
    );
    expect(document.body.querySelector('.role-basic')).not.toBeNull();
    expect(document.body.querySelector('.permission-split')).toBeNull();
    expect(mocks.get).toHaveBeenCalledOnce();
  });

  it('returns to basic information each time the drawer opens', async () => {
    const { button, open } = await mountWorkspace();
    button(roleLabels.features, '.workspace-tabs button').click();
    await flush();
    open.value = false;
    await flush();
    open.value = true;
    await flush();
    expect(document.body.querySelector('.workspace-tabs .active')?.textContent?.trim()).toBe(
      roleLabels.basic,
    );
  });

  it('retains an opened permission panel when switching tabs without requesting another workspace', async () => {
    const { button } = await mountWorkspace();
    button(roleLabels.features, '.workspace-tabs button').click();
    await vi.waitFor(() =>
      expect(document.body.querySelector('.function-menu-nav input[placeholder]')).not.toBeNull(),
    );
    const input = document.body.querySelector<HTMLInputElement>(
      '.function-menu-nav input[placeholder]',
    )!;
    input.value = '页面筛选';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    button(roleLabels.basic, '.workspace-tabs button').click();
    await flush();
    button(roleLabels.features, '.workspace-tabs button').click();
    await flush();
    expect(
      document.body.querySelector<HTMLInputElement>('.function-menu-nav input[placeholder]')?.value,
    ).toBe('页面筛选');
    expect(mocks.get).toHaveBeenCalledOnce();
  });

  it('keeps unsaved edits when dismissal is cancelled and closes only after confirmation', async () => {
    const { open, router } = await mountWorkspace();
    const input = document.body.querySelector<HTMLInputElement>('[data-field="name"] input')!;
    expect(input).not.toBeNull();
    input.value = '抽屉中的未保存名称';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    const confirm = vi.spyOn(Modal, 'confirm').mockImplementation((options) => {
      options.onCancel?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    document.body.querySelector<HTMLElement>('.ant-drawer-mask')!.click();
    await flush();
    expect(confirm).toHaveBeenCalledOnce();
    expect(open.value).toBe(true);
    expect(input.value).toBe('抽屉中的未保存名称');
    confirm.mockImplementation((options) => {
      options.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    document.body.querySelector<HTMLButtonElement>('.workspace-header button')!.click();
    await flush();
    expect(open.value).toBe(false);
    await router.push('/flow');
    expect(router.currentRoute.value.path).toBe('/flow');
    expect(confirm).toHaveBeenCalledTimes(2);
  });

  it('preserves grants in unvisited tabs when saving basic information', async () => {
    const workspace = {
      role: {
        id: '2',
        name: '管理员',
        code: 'admin',
        status: 1,
        dataScope: 4,
        fieldPermissions: ['system:user.phone:hidden'],
        apiPermissions: ['openapi:config:read'],
        deptIds: ['10'],
      },
      version: 'role-v1',
      catalogVersion: 'catalog-v1',
      canGrantAllData: false,
      menuIds: ['1', '2'],
      menus: [],
      fields: [],
      departments: [],
      apis: [],
    };
    mocks.get.mockResolvedValue(workspace);
    const { button } = await mountWorkspace();
    const input = document.body.querySelector<HTMLInputElement>('[data-field="name"] input')!;
    expect(input).not.toBeNull();
    input.value = '新名称';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    button(roleLabels.save, '.workspace-footer button').click();
    await flush();
    expect(mocks.post).toHaveBeenCalledWith(
      '/admin/role/permissions/create',
      expect.objectContaining({
        name: '新名称',
        menuIds: ['1', '2'],
        deptIds: ['10'],
        dataScope: 4,
        fieldPermissions: ['system:user.phone:hidden'],
        apiPermissions: ['openapi:config:read'],
        version: 'role-v1',
        catalogVersion: 'catalog-v1',
      }),
    );
  });
});

describe('role workspace with no registered API', () => {
  it('renders an empty API tab and allows switching pages with an empty API catalog', async () => {
    const { host, router, errors, button } = await mountWorkspace();
    expect(errors).toEqual([]);
    button(roleLabels.api, '.workspace-tabs button').click();
    await flush();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain(apiLabels.registrationRequired),
    );
    expect(errors).toEqual([]);
    const confirm = vi.spyOn(Modal, 'confirm');
    await router.push('/flow');
    await flush();
    expect(router.currentRoute.value.path).toBe('/flow');
    expect(host.querySelector('h1')?.textContent).toBe('我的待办');
    expect(confirm).not.toHaveBeenCalled();
  });

  it('still protects unsaved role edits when the API catalog is empty', async () => {
    const { router, errors, button } = await mountWorkspace();
    expect(errors).toEqual([]);
    button(roleLabels.basic, '.workspace-tabs button').click();
    await flush();
    const input = document.body.querySelector<HTMLInputElement>('[data-field="name"] input')!;
    input.value = '未保存名称';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    const confirm = vi.spyOn(Modal, 'confirm').mockImplementation((options) => {
      options.onCancel?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await router.push('/flow');
    expect(confirm).toHaveBeenCalledOnce();
    expect(router.currentRoute.value.path).toBe('/role');
    expect(input.value).toBe('未保存名称');
  });
});
