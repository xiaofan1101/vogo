import type { DirectiveBinding, Slots } from 'vue';

import { computed, createApp, h, nextTick, reactive } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { completeListFilterFields } from '#/utils/complete-list-filter-fields';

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
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('../detail.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];
const RENAMED_AT = '2026-12-15T08:00:00Z';
// 恢复备份时撞名、被自动改名的账号带着改名前的账号名和时间；普通账号没有。
const renamed = {
  deptId: '0',
  id: '5',
  isLocked: false,
  restoreRenamedAt: RENAMED_AT,
  restoreRenamedFrom: 'ops',
  roleIds: [],
  status: 1,
  username: 'ops_restored',
};
const plain = {
  ...renamed,
  id: '6',
  restoreRenamedAt: '',
  restoreRenamedFrom: '',
  username: 'bob',
};

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !mocks.codes.includes(binding.value)) element.remove();
}

async function mountUsers() {
  mocks.get.mockResolvedValue({ items: [renamed, plain], searchableFields: [], total: 2 });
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

function rowOf(username: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row')].find(
    (row) => row.querySelector('[title]')?.getAttribute('title') === username,
  )!;
}

function buttonsOf(username: string) {
  return [...rowOf(username).querySelectorAll<HTMLButtonElement>('button')].map((button) =>
    button.textContent?.trim(),
  );
}

function listRequests() {
  return mocks.get.mock.calls.filter(([url]) => url === '/admin/user/list').length;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
  mocks.codes = [];
});

describe('accounts renamed by a backup restore', () => {
  it('tags the renamed account and shows its original username on hover', async () => {
    await mountUsers();

    const tag = rowOf('ops_restored').querySelector<HTMLElement>('[data-restore-renamed]');
    expect(tag?.textContent?.trim()).toBe('system.user.restoreRename.tag');
    expect(rowOf('bob').querySelector('[data-restore-renamed]')).toBeNull();

    tag!.dispatchEvent(new MouseEvent('mouseenter', { bubbles: true }));
    await flush();
    await new Promise((resolve) => setTimeout(resolve, 200));
    await flush();
    expect(document.querySelector('.ant-tooltip-inner')?.textContent).toBe(
      `system.user.restoreRename.tooltip ${formatDateTime(RENAMED_AT)} ops`,
    );
  });

  it('marks the rename as handled after confirmation and reloads the list', async () => {
    mocks.codes = ['system:user:edit'];
    const confirm = vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountUsers();
    // 只有被自动改名的账号有「已处理」。
    expect(buttonsOf('bob')).not.toContain('system.user.restoreRename.handled');

    const before = listRequests();
    [...rowOf('ops_restored').querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'system.user.restoreRename.handled')!
      .click();
    await flush();

    expect(confirm.mock.calls[0]![0].content).toBe(
      'system.user.restoreRename.confirmContent ops ops_restored',
    );
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/restore-rename-handled', { id: '5' });
    expect(listRequests()).toBe(before + 1);
  });

  it('hides the handled action without the edit permission', async () => {
    await mountUsers();
    expect(buttonsOf('ops_restored')).not.toContain('system.user.restoreRename.handled');
  });

  it('offers the "renamed on restore" filter only when the original username is visible', () => {
    const filter = (searchable: string[]) =>
      completeListFilterFields('user', [], searchable).find(
        (field) => field.key === 'filter.restoreRenamed',
      );

    expect(filter(['restoreRenamedFrom'])).toMatchObject({
      kind: 'select',
      label: 'listFilter.fields.restoreRenamed',
      options: [{ value: 'true' }, { value: 'false' }],
    });
    expect(filter([])).toBeUndefined();
  });
});
