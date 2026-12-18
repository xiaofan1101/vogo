import type { Slots } from 'vue';

import type { MemberApi } from '#/api/member/member';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import MemberList from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), remove: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { localPassword: true } }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => h('i') } }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/member/member', () => ({
  deleteMemberApi: api.remove,
  getMemberGroupListApi: vi.fn(async () => ({ items: [], total: 0 })),
  getMemberLevelListApi: vi.fn(async () => ({ items: [], total: 0 })),
  getMemberListApi: api.list,
  importMembersApi: vi.fn(),
  resetMemberMfaApi: vi.fn(),
  setMemberStatusApi: vi.fn(),
}));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: vi.fn() }));
// 声明事件，免得 @change 落到根元素上，被表格勾选框冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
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
const dialog = vi.hoisted(() => async () => {
  const vue = await import('vue');
  return {
    default: vue.defineComponent({
      setup: (_, { expose }) => {
        expose({ open: () => {} });
        return () => null;
      },
    }),
  };
});
vi.mock('../components/balance-dialog.vue', dialog);
vi.mock('../components/group-dialog.vue', dialog);
vi.mock('../components/member-editor.vue', dialog);
vi.mock('../components/password-dialog.vue', dialog);
vi.mock('../components/points-dialog.vue', dialog);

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
  const app = createApp({ render: () => h(MemberList) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function member(id: string, username: string) {
  return { id, username } as MemberApi.MemberItem;
}

function button(root: ParentNode, label: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

// 单条删除后，已经不存在的行不能留在勾选里，否则之后的批量操作会带上它们整批失败。
describe('member single delete', () => {
  it('clears the batch selection after deleting a single row', async () => {
    const alice = member('1', 'alice');
    const bob = member('2', 'bob');
    api.list.mockResolvedValue({ items: [alice, bob], searchableFields: [], total: 2 });
    api.remove.mockResolvedValue({});
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountPage();

    for (const checkbox of document.querySelectorAll<HTMLInputElement>(
      '.ant-table-tbody .ant-checkbox-input',
    )) {
      checkbox.click();
      await flush();
    }
    expect(document.body.textContent).toContain('operations.common.selectedCount:{"count":2}');

    api.list.mockResolvedValue({ items: [bob], searchableFields: [], total: 1 });
    const aliceRow = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].find(
      (row) => row.textContent?.includes('alice'),
    )!;
    button(aliceRow, 'common.more').click();
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')]
      .find((item) => item.textContent?.trim() === 'member.common.delete')!
      .click();
    await flush();

    expect(api.remove).toHaveBeenCalledExactlyOnceWith(['1']);
    expect(document.body.textContent).toContain('operations.common.selectedCount:{"count":0}');
    expect(document.querySelectorAll('.ant-table-tbody .ant-checkbox-checked')).toHaveLength(0);
    expect(button(document, 'operations.common.batchDelete').disabled).toBe(true);
    expect(button(document, 'operations.member.bulkSetGroup').disabled).toBe(true);
  });
});
