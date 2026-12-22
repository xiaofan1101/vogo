import type { DirectiveBinding, Slots } from 'vue';

import { computed, createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ codes: [] as string[], get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('../detail.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 与 v-access:code 的真实行为一致：没有权限码时移除元素。
function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !mocks.codes.includes(binding.value)) element.remove();
}

const account = { deptId: '0', roleIds: [], status: 1 };
const responses: Record<string, unknown> = {
  '/admin/dept/list': {
    items: [{ hasChildren: false, id: '30', name: '研发部', pid: '0', status: 1 }],
    total: 1,
  },
  '/admin/role/list': { items: [{ code: 'ops', id: '40', name: '运维' }], total: 1 },
  '/admin/user/list': {
    items: [
      { ...account, id: '5', username: 'alice' },
      { ...account, id: '6', username: 'bob' },
    ],
    searchableFields: [],
    total: 2,
  },
};

async function mountUsers() {
  mocks.get.mockImplementation(async (url: string) => responses[url]);
  mocks.post.mockResolvedValue({});
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(UserManagement) });
  app.use(Antd);
  app.directive('access', { mounted: removeWithoutCode });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function buttonLabels(root: ParentNode) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].map((button) =>
    button.textContent?.trim(),
  );
}

function clickButton(root: ParentNode, label: string) {
  [...root.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === label)!
    .click();
}

async function selectAllRows() {
  document.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
  await flush();
}

function dialogTitled(title: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-modal')].find(
    (modal) => modal.querySelector('.ant-modal-title')?.textContent?.trim() === title,
  )!;
}

async function chooseOption(dialog: HTMLElement, label: string) {
  dialog
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
    .find((option) => option.textContent?.trim() === label)!
    .click();
  await flush();
}

async function chooseTreeOption(dialog: HTMLElement, label: string) {
  dialog
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-select-tree-node-content-wrapper')]
    .find((option) => option.textContent?.trim() === label)!
    .click();
  await flush();
}

async function typePassword(dialog: HTMLElement, password: string) {
  const input = dialog.querySelector<HTMLInputElement>('input[type="password"]')!;
  input.value = password;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function confirmDialog(dialog: HTMLElement) {
  dialog.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  mocks.codes = [];
});

describe('user batch actions', () => {
  it('moves the selected accounts to a department and grants them a role', async () => {
    mocks.codes = ['system:user:edit', 'system:role:edit', 'system:dept:list', 'system:role:list'];
    await mountUsers();
    // 没有重置密码权限时不提供批量重置密码。
    expect(buttonLabels(document)).not.toContain('system.texts.batchResetPassword');

    // 部门在打开选择框时才按上级分批取，列表页不预先读出全部部门。
    expect(mocks.get.mock.calls.map(([url]) => url)).not.toContain('/admin/dept/list');
    await selectAllRows();
    clickButton(document, 'system.texts.batchChangeDept');
    await flush();
    let dialog = dialogTitled('system.texts.batchChangeDept');
    await chooseTreeOption(dialog, '研发部');
    expect(mocks.get).toHaveBeenCalledWith('/admin/dept/list', {
      params: { page: 1, pageSize: 100 },
      paramsSerializer: 'brackets',
    });
    await confirmDialog(dialog);
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/dept', { deptId: '30', ids: ['5', '6'] });

    await selectAllRows();
    clickButton(document, 'system.texts.batchAssignRole');
    await flush();
    dialog = dialogTitled('system.texts.batchAssignRole');
    await chooseOption(dialog, '运维 (ops)');
    await confirmDialog(dialog);
    expect(mocks.post).toHaveBeenCalledWith('/admin/role/members/add', {
      roleId: '40',
      userIds: ['5', '6'],
    });
  });

  it('resets the password of the selected accounts or of a single account', async () => {
    // 能看部门和角色，但没有改账号和改角色的权限：不提供调整部门和授予角色。
    mocks.codes = ['system:user:resetPwd', 'system:dept:list', 'system:role:list'];
    await mountUsers();
    expect(buttonLabels(document)).not.toContain('system.texts.batchChangeDept');
    expect(buttonLabels(document)).not.toContain('system.texts.batchAssignRole');

    await selectAllRows();
    clickButton(document, 'system.texts.batchResetPassword');
    await flush();
    let dialog = dialogTitled('system.texts.batchResetPassword');
    await typePassword(dialog, 'Batch#2026');
    await confirmDialog(dialog);
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/reset-password', {
      ids: ['5', '6'],
      password: 'Batch#2026',
    });

    const bob = [
      ...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row'),
    ].find((row) => row.textContent?.includes('bob'))!;
    clickButton(bob, 'system.texts.resetPassword');
    await flush();
    dialog = dialogTitled('system.texts.resetPassword');
    await typePassword(dialog, 'Single#2026');
    await confirmDialog(dialog);
    expect(mocks.post).toHaveBeenLastCalledWith('/admin/user/reset-password', {
      ids: ['6'],
      password: 'Single#2026',
    });
  });
});
