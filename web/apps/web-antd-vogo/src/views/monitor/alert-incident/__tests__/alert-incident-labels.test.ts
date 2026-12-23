import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AlertIncidentPage from '../index.vue';

const api = vi.hoisted(() => ({ detail: vi.fn(), list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key, $te: () => true }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', slots.default?.());
    },
  },
}));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/api/monitor/operations', () => ({
  acknowledgeAlertIncidentApi: vi.fn(),
  getAlertIncidentDetailApi: api.detail,
  getAlertIncidentListApi: api.list,
  resolveAlertIncidentApi: vi.fn(),
}));

const incident = {
  currentValue: 1,
  deliveries: ['inbox', 'email', 'webhook', 'bot'].map((channel, index) => ({
    channel,
    error: '',
    id: channel,
    receiverMasked: '***',
    retryCount: 0,
    sentAt: '',
    kind: index === 3 ? 'resolved' : 'firing',
    status: ['sent', 'queued', 'failed', 'cancelled'][index],
  })),
  id: '1',
  metric: 'telemetry.dropped',
  ruleName: 'rule',
  status: 'firing',
  summary: 'summary',
  thresholdValue: 0,
};
let unmount = () => {};
afterEach(() => unmount());

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

const texts = (selector: string) =>
  [...document.querySelectorAll(selector)].map((node) => node.textContent?.trim());

describe('告警事件页的状态和渠道', () => {
  it('列表和详情都显示文案，不显示接口里的编码', async () => {
    api.list.mockResolvedValue({ items: [incident], total: 1 });
    api.detail.mockResolvedValue({ item: incident });
    const root = document.createElement('div');
    document.body.append(root);
    const app = createApp(AlertIncidentPage);
    app.use(Antd).directive('access', {});
    app.mount(root);
    unmount = () => {
      app.unmount();
      root.remove();
    };
    await flush();
    expect(texts('main .ant-tag')).toEqual(['operations.alert.firing']);

    [...document.querySelectorAll<HTMLElement>('main button, main a')]
      .find((node) => node.textContent?.includes('operations.common.detail'))!
      .click();
    await flush();
    expect(texts('.ant-drawer .ant-descriptions .ant-tag')).toEqual(['operations.alert.firing']);
    expect(texts('.ant-drawer tbody tr.ant-table-row td:first-child')).toEqual([
      'operations.alert.deliveryKinds.firing',
      'operations.alert.deliveryKinds.firing',
      'operations.alert.deliveryKinds.firing',
      'operations.alert.deliveryKinds.resolved',
    ]);
    expect(texts('.ant-drawer tbody tr.ant-table-row td:nth-child(2)')).toEqual([
      'notification-center.inbox',
      'notification-center.email',
      'Webhook',
      'bot.channel',
    ]);
    expect(texts('.ant-drawer tbody tr.ant-table-row td:last-child')).toEqual([
      'task-center.status.sent',
      'task-center.status.queued',
      'task-center.status.failed',
      'task-center.status.cancelled',
    ]);
  });
});
