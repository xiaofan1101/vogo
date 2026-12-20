import type { Slots } from 'vue';

import type { UserApi } from '#/api/system/user';

import { computed, createApp, h, nextTick, reactive, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserEdit from '../edit.vue';
import UserManagement from '../index.vue';
import { isUserOperationLocked } from '../user-operations';

const mocks = vi.hoisted(() => ({ list: vi.fn(), roles: [] as string[] }));
vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) =>
      codes.every((code) =>
        ['system:user:delete', 'system:user:edit', 'system:user:resetPwd'].includes(code),
      ),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({
  useUserStore: () => ({ userInfo: { roles: mocks.roles, userId: '1' } }),
}));
vi.mock('#/api/system/user', () => ({
  deleteUserApi: vi.fn(),
  createUserApi: vi.fn(),
  updateUserApi: vi.fn(),
  getUserListApi: mocks.list,
  importUsersApi: vi.fn(),
  lockUserApi: vi.fn(),
  resetUserPasswordApi: vi.fn(),
  setUserDeptApi: vi.fn(),
  setUserStatusApi: vi.fn(),
  unlockUserApi: vi.fn(),
}));
vi.mock('#/api/system/user-mfa', () => ({ resetUserMfaApi: vi.fn() }));
vi.mock('#/api/system/dept', () => ({ getDeptListApi: vi.fn() }));
vi.mock('#/api/system/post', () => ({ getPostListApi: vi.fn() }));
vi.mock('#/api/system/role', () => ({ addRoleMembersApi: vi.fn(), getRoleListApi: vi.fn() }));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn().mockResolvedValue({ items: {} }),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
}));
// 页面监听 change 事件；不声明时会落到根元素上，被表格勾选框冒泡的原生 change 触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));

const base = { id: '7', isLastPlatformSuperAdmin: false, isPlatformSuperAdmin: false };
const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(render: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

const account = { deptId: '0', roleIds: [], status: 1 };

function rowOf(username: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row')].find(
    (row) => row.textContent?.includes(username),
  )!;
}

async function rowControls(username: string) {
  const row = rowOf(username);
  const button = (label: string) =>
    [...row.querySelectorAll<HTMLButtonElement>('button')].find(
      (item) => item.textContent?.trim() === label,
    )!;
  button('common.more').click();
  await flush();
  const menu = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu')].at(-1)!;
  const disabled = (label: string) =>
    [...menu.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')]
      .find((item) => item.textContent?.trim() === label)!
      .classList.contains('ant-dropdown-menu-item-disabled');
  const result = {
    checkbox: row.querySelector<HTMLInputElement>('.ant-checkbox-input')!.disabled,
    delete: disabled('system.texts.delete'),
    edit: button('system.texts.edit').disabled,
    resetPassword: disabled('system.texts.resetPassword'),
    status: row.querySelector('.ant-switch')!.classList.contains('ant-switch-disabled'),
  };
  button('common.more').click();
  await flush();
  return result;
}

function lockedFields() {
  const field = (label: string) =>
    [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-form-item')].find(
      (item) => item.querySelector('.ant-form-item-label')?.textContent?.trim() === label,
    )!;
  return {
    role: field('system.texts.role').querySelector('.ant-select-disabled') !== null,
    status: field('system.texts.status').querySelector('.ant-select-disabled') !== null,
    validity:
      field('system.texts.accountValidity').querySelector('.ant-segmented-disabled') !== null,
  };
}

async function mountEdit(partial: Partial<UserApi.Item>) {
  const open = ref(false);
  const record = partial as UserApi.Item;
  mount(() =>
    h(UserEdit, {
      'onUpdate:open': (value: boolean) => (open.value = value),
      open: open.value,
      record,
    }),
  );
  open.value = true;
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  mocks.roles = [];
});

describe('user operations that would lock administrators out', () => {
  it('locks the signed-in account and protected super administrators', () => {
    const context = { currentIsPlatformSuperAdmin: false, currentUserId: '7' };
    expect(isUserOperationLocked(base, context)).toBe(true);
    expect(isUserOperationLocked({ ...base, id: '8' }, context)).toBe(false);
    expect(isUserOperationLocked({ ...base, id: '8', isPlatformSuperAdmin: true }, context)).toBe(
      true,
    );
    expect(
      isUserOperationLocked(
        { ...base, id: '8', isLastPlatformSuperAdmin: true, isPlatformSuperAdmin: true },
        { ...context, currentIsPlatformSuperAdmin: true },
      ),
    ).toBe(true);
  });

  it('keeps the own account and a platform super administrator out of reach in the user list', async () => {
    mocks.list.mockResolvedValue({
      items: [
        { ...account, id: '1', username: 'me' },
        { ...account, id: '8', isPlatformSuperAdmin: true, username: 'root' },
        { ...account, id: '9', username: 'carol' },
      ],
      searchableFields: [],
      total: 3,
    });
    mount(() => h(UserManagement));
    await flush();

    expect(await rowControls('me')).toEqual({
      checkbox: true,
      delete: true,
      edit: false,
      resetPassword: true,
      status: true,
    });
    expect(await rowControls('root')).toEqual({
      checkbox: true,
      delete: true,
      edit: true,
      resetPassword: true,
      status: true,
    });
    expect(await rowControls('carol')).toEqual({
      checkbox: false,
      delete: false,
      edit: false,
      resetPassword: false,
      status: false,
    });
    expect(rowOf('root').textContent).toContain('system.texts.platformSuperAdministrator');
  });

  it('lets only a platform super administrator change another one’s roles, status and validity', async () => {
    const root = { ...account, id: '8', isPlatformSuperAdmin: true, username: 'root' };
    await mountEdit(root);
    expect(lockedFields()).toEqual({ role: true, status: true, validity: true });

    cleanup.splice(0).forEach((dispose) => dispose());
    mocks.roles = ['superadmin'];
    await mountEdit(root);
    expect(lockedFields()).toEqual({ role: false, status: false, validity: false });

    // 最后一个平台超级管理员谁都不能改，避免平台失去超级管理员。
    cleanup.splice(0).forEach((dispose) => dispose());
    await mountEdit({ ...root, isLastPlatformSuperAdmin: true });
    expect(lockedFields()).toEqual({ role: true, status: true, validity: true });
  });
});
