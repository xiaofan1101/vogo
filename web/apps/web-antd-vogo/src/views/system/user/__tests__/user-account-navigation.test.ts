import type { Slots, VNode } from 'vue';

import { createApp, h, KeepAlive, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
const fieldsReady = ref(true);
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { userId: '1', roles: [] } }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/user', () => ({
  getUserListApi: api.list,
  deleteUserApi: vi.fn(),
  importUsersApi: vi.fn(),
  lockUserApi: vi.fn(),
  resetUserPasswordApi: vi.fn(),
  setUserStatusApi: vi.fn(),
  unlockUserApi: vi.fn(),
}));
vi.mock('#/api/system/dept', () => ({ DEPT_PAGE_SIZE: 100, getDeptListApi: vi.fn() }));
vi.mock('#/api/system/role', () => ({ getRoleListApi: vi.fn() }));
vi.mock('#/api/system/post', () => ({ getPostListApi: vi.fn() }));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: vi.fn() }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ ready: fieldsReady }),
}));
vi.mock('#/utils/complete-list-filter-fields', () => ({ completeListFilterFields: () => [] }));
vi.mock('#/utils/date-picker-presets', () => ({ createDatePickerPresets: () => [] }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));

const accountId = '9007199254740993';
const cleanups: (() => void)[] = [];
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.clearAllMocks();
});

/** 等页面发出第一次用户列表请求。 */
async function waitForUserList() {
  await vi.waitFor(() => expect(api.list).toHaveBeenCalled());
}

async function mountUsers(ready = true) {
  fieldsReady.value = ready;
  api.list.mockResolvedValue({ items: [], searchableFields: ['realName'], total: 0 });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/system/user', name: 'UserManagement', component: UserManagement },
      { path: '/system/dept', name: 'DeptManagement', component: { render: () => null } },
    ],
  });
  await router.push({ name: 'UserManagement', query: { userId: accountId } });
  const root = document.createElement('div');
  document.body.append(root);
  const app = createApp({
    render: () =>
      h(RouterView, null, {
        default: ({ Component }: { Component: VNode }) => h(KeepAlive, () => Component),
      }),
  });
  app.directive('access', {});
  app.use(router).use(Antd).mount(root);
  cleanups.push(() => {
    app.unmount();
    root.remove();
  });
  await (ready ? waitForUserList() : nextTick());
  return { root, router };
}

describe('user management account landing', () => {
  it('waits for field permissions so initial hidden filters cannot clear the account target', async () => {
    await mountUsers(false);
    expect(api.list).not.toHaveBeenCalled();
    fieldsReady.value = true;
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ filters: JSON.stringify({ id: accountId }) }),
      ),
    );
  });

  it('passes the exact account ID to the existing list filter without losing precision', async () => {
    await mountUsers();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ filters: JSON.stringify({ id: accountId }), page: 1 }),
    );
  });

  it('clears the landing parameter and exact filter when reset is clicked', async () => {
    const { root, router } = await mountUsers();
    const reset = [...root.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'common.reset',
    );
    expect(reset).toBeDefined();
    reset!.click();
    await vi.waitFor(() => expect(router.currentRoute.value.query.userId).toBeUndefined());
    await vi.waitFor(() => expect(api.list.mock.lastCall?.[0].filters).toBeUndefined());
    expect(root.textContent).not.toContain(accountId);
  });

  it('replaces stale search conditions when another account is opened in the same view', async () => {
    const { root, router } = await mountUsers();
    const username = root.querySelector<HTMLInputElement>(
      'input[placeholder="system.texts.enterAUsername"]',
    )!;
    username.value = 'unrelated-account';
    username.dispatchEvent(new Event('input', { bubbles: true }));
    await router.push({ name: 'UserManagement', query: { userId: '9007199254740995' } });
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({
          filters: JSON.stringify({ id: '9007199254740995' }),
          username: undefined,
          page: 1,
        }),
      ),
    );
  });

  it('clears the account filter when returning from departments through the ordinary user entry', async () => {
    const { router } = await mountUsers();
    await router.push('/system/dept');
    await router.push('/system/user');
    await vi.waitFor(() => expect(api.list.mock.lastCall?.[0].filters).toBeUndefined());
  });
});
