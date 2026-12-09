import type { Slots } from 'vue';

import type { UserApi } from '#/api/system/user';

import { computed, createApp, h, nextTick, reactive, ref } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserEdit from '../edit.vue';
import UserManagement from '../index.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), list: vi.fn() }));
// 带参数的文案把参数值附在键后面，便于断言有效期的起止时间。
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/api/system/user', () => ({
  deleteUserApi: vi.fn(),
  editUserApi: api.edit,
  getUserListApi: api.list,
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

// 弹窗在 open 由关到开时才按记录重置表单，与页面里的用法一致。
async function mountEdit(record?: Partial<UserApi.Item>) {
  const open = ref(false);
  mount(() =>
    h(UserEdit, {
      'onUpdate:open': (value: boolean) => (open.value = value),
      open: open.value,
      record: record as undefined | UserApi.Item,
    }),
  );
  open.value = true;
  await flush();
}

function validityInputs() {
  return [
    ...document.querySelectorAll<HTMLInputElement>(
      '[data-field="validityRange"] .ant-picker input',
    ),
  ].map((input) => input.value);
}

async function chooseValidityMode(label: string) {
  const option = [
    ...document.querySelectorAll<HTMLElement>('[data-field="validityRange"] .ant-segmented-item'),
  ].find((item) => item.textContent?.trim() === label)!;
  option.querySelector('input')!.dispatchEvent(new Event('change', { bubbles: true }));
  await flush();
}

async function submitEdit() {
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

const account = {
  deptId: '0',
  id: '5',
  roleIds: [],
  status: 1,
  username: 'alice',
} satisfies Partial<UserApi.Item>;

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('account validity', () => {
  it('edits the validity period of an account and clears it when made permanent', async () => {
    api.edit.mockResolvedValue({});
    await mountEdit({
      ...account,
      validFrom: '2026-01-01 00:00:00',
      validUntil: '2026-12-31 23:59:59',
    });
    expect(validityInputs()).toEqual(['2026-01-01 00:00:00', '2026-12-31 23:59:59']);

    await chooseValidityMode('system.texts.permanent');
    expect(validityInputs()).toEqual([]);
    await submitEdit();

    expect(api.edit).toHaveBeenCalledOnce();
    const saved = api.edit.mock.calls[0]![0] as UserApi.EditParams;
    expect(saved.validFrom).toBeUndefined();
    expect(saved.validUntil).toBeUndefined();
  });

  it('asks for a start or end time before saving a limited validity period', async () => {
    const warning = vi.spyOn(message, 'warning').mockReturnValue(vi.fn() as never);
    await mountEdit(account);
    expect(validityInputs()).toEqual([]);

    await chooseValidityMode('system.texts.customValidityPeriod');
    expect(validityInputs()).toEqual(['', '']);
    await submitEdit();

    expect(api.edit).not.toHaveBeenCalled();
    expect(warning).toHaveBeenCalledWith(
      'system.texts.setAtLeastAnEffectiveTimeOrAnExpirationTime',
    );
  });

  it('lists each account as permanent or with its validity period', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...account, id: '5', username: 'alice' },
        { ...account, id: '6', username: 'bob', validUntil: '2026-12-31 23:59:59' },
      ],
      searchableFields: [],
      total: 2,
    });
    mount(() => h(UserManagement));
    await flush();

    const header = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
      cell.textContent?.trim(),
    );
    const column = header.indexOf('system.texts.accountValidity');
    expect(column).toBeGreaterThan(-1);
    const validity = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map(
      (row) => row.children[column]?.textContent?.trim(),
    );
    expect(validity).toEqual([
      'system.texts.permanent',
      'system.texts.arg0ToArg1 system.texts.unlimited 2026-12-31 23:59:59',
    ]);
  });
});
