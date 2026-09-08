import { createApp, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import apiLabels from '../../locales/langs/zh-CN/api-management.json';
import roleLabels from '../../locales/langs/zh-CN/role-permissions.json';
import RoleEdit from '../system/role/edit.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get } }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/composables/use-field-access', () => ({
  refreshFieldAccess: vi.fn(),
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string) =>
    key
      .split('.')
      .slice(1)
      .reduce(
        (value: any, part) => value?.[part],
        key.startsWith('api-management.') ? apiLabels : roleLabels,
      ) || key,
}));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 3; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
beforeEach(() => {
  mocks.get.mockReset().mockResolvedValue({
    role: { id: '2', name: '管理员', code: 'admin', status: 1, dataScope: 1, isBuiltin: true },
    version: 'role-v1',
    catalogVersion: 'catalog-v1',
    canGrantAllData: true,
    menuIds: [],
    menus: [],
    fields: [],
    departments: [],
    apis: null,
  });
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  Modal.destroyAll();
  vi.restoreAllMocks();
  document.body.innerHTML = '';
});

async function mountWorkspace() {
  const errors: unknown[] = [];
  const open = ref(true);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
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
    [...host.querySelectorAll<HTMLButtonElement>(selector)].find(
      (el) => el.textContent?.trim() === label,
    )!;
  return { host, router, errors, button };
}

describe('role workspace with no registered API', () => {
  it('renders an empty API tab and allows switching pages after a legacy null response', async () => {
    const { host, router, errors, button } = await mountWorkspace();
    expect(errors).toEqual([]);
    button(roleLabels.api, '.workspace-tabs button').click();
    await flush();
    expect(host.textContent).toContain(apiLabels.registrationRequired);
    expect(errors).toEqual([]);
    const confirm = vi.spyOn(Modal, 'confirm');
    await router.push('/flow');
    await flush();
    expect(router.currentRoute.value.path).toBe('/flow');
    expect(host.querySelector('h1')?.textContent).toBe('我的待办');
    expect(confirm).not.toHaveBeenCalled();
  });

  it('still protects unsaved role edits when the API catalog is empty', async () => {
    const { host, router, errors, button } = await mountWorkspace();
    expect(errors).toEqual([]);
    button(roleLabels.basic, '.workspace-tabs button').click();
    await flush();
    const input = host.querySelector<HTMLInputElement>('[data-field="name"] input')!;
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
