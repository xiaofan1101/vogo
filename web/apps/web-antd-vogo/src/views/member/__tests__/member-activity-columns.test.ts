import { createApp, h } from 'vue';

import { describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';
import { currentPageRows } from '#/components/resizable-table/export-page';

import BalanceLog from '../balance-log/index.vue';
import Checkin from '../checkin/index.vue';
import PointsLog from '../points-log/index.vue';

const api = vi.hoisted(() => ({
  fields: vi.fn(),
  list: vi.fn(),
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: 'member-activity' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: api.fields }));
vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/api/member/member', () => ({
  getMemberBalanceLogApi: api.list,
  getMemberCheckinListApi: api.list,
  getMemberPointsLogApi: api.list,
}));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));

describe('member activity columns', () => {
  it.each([
    { page: BalanceLog, resource: 'member:balance-log', hidden: 'username', visible: 'memberId' },
    { page: Checkin, resource: 'member:checkin', hidden: 'memberId', visible: 'username' },
  ] as const)(
    'limits $resource display and export to the permitted identifier',
    async ({ page, resource, hidden, visible }) => {
      const row = {
        id: '1',
        memberId: '758362449291872111',
        username: 'member_example',
        amount: 10,
        beforeBalance: 1,
        afterBalance: 11,
      };
      api.list.mockResolvedValue({ items: [row], total: 1 });
      api.fields.mockResolvedValue({ modes: { [resource]: { [hidden]: 'hidden' } }, routes: {} });

      const host = document.createElement('div');
      document.body.append(host);
      const app = createApp({ render: () => h(page) });
      registerAntdComponents(app);
      app.directive('access', {});
      app.mount(host);
      try {
        await vi.waitFor(() => expect(host.textContent).toContain(row[visible]));
        const [header, data] = currentPageRows(host, []);
        expect(header?.[0]).toBe(`operations.member.${visible}`);
        expect(data?.[0]).toBe(row[visible]);
        expect(header).not.toContain(`operations.member.${hidden}`);
        expect(host.textContent).not.toContain(row[hidden]);
        expect(host.textContent).not.toContain(`operations.member.${hidden}`);
        expect(data).not.toContain(row[hidden]);
      } finally {
        app.unmount();
        host.remove();
      }
    },
  );

  it.each([
    { page: BalanceLog, code: 'credit', name: 'operations.member.balanceChangeTypes.credit' },
    {
      page: PointsLog,
      code: 'data_cleared',
      name: 'operations.member.pointsChangeTypes.data_cleared',
    },
    { page: PointsLog, code: 'legacy_type', name: 'legacy_type' },
  ])('shows change type $code as $name', async ({ page, code, name }) => {
    api.list.mockResolvedValue({ items: [{ id: '1', changeType: code, points: 1 }], total: 1 });
    api.fields.mockResolvedValue({ modes: {}, routes: {} });

    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(page) });
    registerAntdComponents(app);
    app.directive('access', {});
    app.mount(host);
    try {
      await vi.waitFor(() => {
        const cells = [...host.querySelectorAll('tbody td')].map((cell) => cell.textContent.trim());
        expect(cells).toContain(name);
      });
    } finally {
      app.unmount();
      host.remove();
    }
  });
});
