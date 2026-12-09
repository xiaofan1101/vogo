import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AlertRulePage from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), save: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key, $te: () => true }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('#/api/monitor/operations', () => ({
  deleteAlertRuleApi: vi.fn(),
  getAlertRuleListApi: api.list,
  saveAlertRuleApi: api.save,
  setAlertRuleStatusApi: vi.fn(),
  silenceAlertRuleApi: vi.fn(),
  testAlertChannelApi: vi.fn(),
}));

// 后端按 UTC 的 RFC 3339 返回静默截止时间。
const SILENCED_UNTIL = '2026-12-09T03:30:47Z';
const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})$/;

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountAndEdit() {
  api.list.mockResolvedValue({
    items: [
      {
        channels: ['email'],
        comparator: '>',
        consecutiveHits: 1,
        cooldownSeconds: 300,
        createdAt: '2026-12-01T00:00:00Z',
        createdBy: '1',
        createdByName: 'admin',
        id: '7',
        metric: 'request.error_rate',
        name: 'errors',
        receivers: ['o***@example.com'],
        remark: '',
        silencedUntil: SILENCED_UNTIL,
        sort: 0,
        status: 1,
        threshold: 5,
        updatedAt: '2026-12-01T00:00:00Z',
        updatedBy: '1',
        updatedByName: 'admin',
        windowMinutes: 5,
      },
    ],
    total: 1,
  });
  api.save.mockResolvedValue({ id: '7' });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(AlertRulePage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
    .find((button) => button.textContent?.trim() === 'operations.common.edit')!
    .click();
  await flush();
}

function silencedUntilInput() {
  return document.querySelector<HTMLInputElement>('[data-field="silencedUntil"] input')!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('alert rule silence time', () => {
  it('shows the saved silence time in local time when editing a rule', async () => {
    await mountAndEdit();

    expect(silencedUntilInput().value).toBe(dayjs(SILENCED_UNTIL).format('YYYY-MM-DD HH:mm:ss'));
  });

  it('saves the picked silence time with its time zone offset', async () => {
    await mountAndEdit();

    silencedUntilInput().dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    document
      .querySelector<HTMLElement>('.ant-picker-cell[title="2026-12-20"] .ant-picker-cell-inner')!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-picker-ok button')!.click();
    await flush();
    const shown = silencedUntilInput().value;
    const receivers = document.querySelector<HTMLTextAreaElement>(
      '[data-field="receivers"] textarea',
    )!;
    receivers.value = 'ops@example.com';
    receivers.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-modal .ant-btn-primary')!.click();
    await flush();

    expect(shown.startsWith('2026-12-20 ')).toBe(true);
    const sent = api.save.mock.calls[0]?.[0]?.silencedUntil as string;
    // 后端把不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    expect(sent).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(sent).format('YYYY-MM-DD HH:mm:ss')).toBe(shown);
  });
});
