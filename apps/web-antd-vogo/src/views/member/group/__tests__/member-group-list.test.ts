import type { Slots } from 'vue';

import type { MemberApi } from '#/api/member/member';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import MemberGroup from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/member/member', () => ({
  deleteMemberGroupApi: vi.fn(),
  getMemberGroupListApi: api.list,
  getMemberMenuListApi: vi.fn(async () => ({ items: [] })),
  createMemberGroupApi: vi.fn(),
  updateMemberGroupApi: vi.fn(),
  setMemberGroupStatusApi: vi.fn(),
}));
// 声明事件，免得 @change 落到根元素上，被表格勾选框冒泡上来的原生 change 事件触发。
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

async function mountPage(items: MemberApi.GroupItem[]) {
  api.list.mockResolvedValue({ items, total: items.length });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(MemberGroup) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function cellUnder(title: string) {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  const row = document.querySelector('.ant-table-tbody tr.ant-table-row');
  return row?.children[headers.indexOf(title)]?.textContent?.trim() ?? '';
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('member group list', () => {
  it('shows creation and modification times in local time instead of the raw UTC value', async () => {
    const createdAt = '2026-12-09T03:30:47Z';
    const updatedAt = '2026-12-09T05:06:07Z';
    await mountPage([
      {
        code: 'vip',
        createdAt,
        createdBy: '1',
        createdByName: 'admin',
        id: '7',
        menuIds: [],
        name: 'VIP',
        remark: '',
        sort: 0,
        status: 1,
        updatedAt,
        updatedBy: '1',
        updatedByName: 'admin',
      },
    ]);

    expect(cellUnder('operations.common.createdAt')).toBe(
      dayjs(createdAt).format('YYYY-MM-DD HH:mm:ss'),
    );
    expect(cellUnder('operations.common.updatedAt')).toBe(
      dayjs(updatedAt).format('YYYY-MM-DD HH:mm:ss'),
    );
  });
});
