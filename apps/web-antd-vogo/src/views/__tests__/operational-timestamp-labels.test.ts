import type { Component, Slots } from 'vue';

import { computed, createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

// 记录时间与其他时间字段取不同年份，确认标签下的那一列显示的正是 createdAt。
const CREATED_YEAR = '2031';
const record = {
  createdAt: `${CREATED_YEAR}-03-04T05:06:07Z`,
  expiresAt: '2026-12-31T00:00:00Z',
  finishedAt: '2026-12-01T00:00:00Z',
  id: '1',
  memberId: '9',
  sentAt: '2026-12-01T00:00:00Z',
  status: 'succeeded',
  updatedAt: '2026-12-01T00:00:00Z',
  username: 'member9',
};
const mocks = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock('#/api/request', () => ({
  apiBaseURL: '/api/v1',
  requestClient: { download: vi.fn(), get: mocks.request, post: mocks.request },
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
}));
// 声明事件，免得 @change 落到根元素上，被页面里冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [slots.search?.(), slots.extra?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage(page: Component) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(page) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

// 按表头找到那张表（列表或抽屉里的明细表），返回该列第一行的文字。
function cellUnder(title: string) {
  const headersOf = (table: Element) =>
    [...table.querySelectorAll('.ant-table-thead th')].map((cell) => cell.textContent?.trim());
  const table = [...document.querySelectorAll('.ant-table')].find((item) =>
    headersOf(item).includes(title),
  );
  expect(table, title).toBeInstanceOf(HTMLElement);
  const row = table!.querySelector('.ant-table-tbody tr.ant-table-row');
  return row?.children[headersOf(table!).indexOf(title)]?.textContent ?? '';
}

async function clickRowButton(label: string) {
  [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
    .find((button) => button.textContent?.trim() === label)!
    .click();
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

interface TimestampCase {
  label: string;
  load: () => Promise<{ default: Component }>;
  name: string;
  /** 记录在抽屉里的明细表中时，先点行内这个按钮打开。 */
  reveal?: string;
}

const cases: TimestampCase[] = [
  {
    label: 'operations.member.changedAt',
    load: () => import('../member/balance-log/index.vue'),
    name: 'member balance log',
  },
  {
    label: 'operations.member.checkinAt',
    load: () => import('../member/checkin/index.vue'),
    name: 'member check-ins',
  },
  {
    label: 'operations.member.sentAt',
    load: () => import('../member/notice/index.vue'),
    name: 'member notice recipients',
    reveal: 'operations.member.recipients',
  },
  {
    label: 'operations.member.changedAt',
    load: () => import('../member/points-log/index.vue'),
    name: 'member points log',
  },
  {
    label: 'operations.sms.requestedAt',
    load: () => import('../notification-center/sms-log.vue'),
    name: 'SMS log',
  },
  {
    label: 'system.dataExport.submittedAt',
    load: () => import('../system/data-export/index.vue'),
    name: 'data exports',
  },
  {
    label: 'operations.export.submittedAt',
    load: () => import('../system/export-task/index.vue'),
    name: 'export tasks',
  },
  {
    label: 'tenant.backup.submittedAt',
    load: () => import('../tenant/backup/index.vue'),
    name: 'tenant backups',
  },
];

// 只读的流水、日志和任务列表里，记录时间按业务事件命名，不叫笼统的「创建时间」。
describe('operational timestamp labels', () => {
  it.each(cases)(
    'labels the record time of $name by its business event',
    async ({ label, load, reveal }) => {
      mocks.request.mockResolvedValue({ items: [record], retentionDays: 7, total: 1 });
      const page = await load();
      await mountPage(page.default);
      if (reveal) await clickRowButton(reveal);

      expect(cellUnder(label)).toContain(CREATED_YEAR);
    },
  );
});
