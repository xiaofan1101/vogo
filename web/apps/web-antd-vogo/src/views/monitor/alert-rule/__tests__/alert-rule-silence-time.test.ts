import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { setupDatePickerTimezone } from '#/adapter/date-picker-timezone';

import AlertRulePage from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), save: vi.fn() }));
// 应用里 ant-design-vue 用的是 es 版；vitest 加载的是 CommonJS 版（lib），选择器读的是 lib 里那份 dayjs 配置。
vi.mock(
  'ant-design-vue/es/vc-picker/generate/dayjs',
  () => import('ant-design-vue/lib/vc-picker/generate/dayjs'),
);
vi.mock('#/locales', () => ({ $t: (key: string) => key, $te: () => true }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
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
  createAlertRuleApi: api.save,
  updateAlertRuleApi: api.save,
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

async function pickDayAndSave(date: string) {
  silencedUntilInput().dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  document
    .querySelector<HTMLElement>(`.ant-picker-cell[title="${date}"] .ant-picker-cell-inner`)!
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
  document.querySelector<HTMLButtonElement>('.ant-drawer .ant-btn-primary')!.click();
  await flush();
  return { sent: api.save.mock.calls[0]?.[0]?.silencedUntil as string, shown };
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
  // 与 bootstrap 一致：选择器按界面时区。
  setupDatePickerTimezone();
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
  setCurrentTimezone();
});

describe('告警规则页的渠道', () => {
  it('列表和编辑表单都显示文案，不显示接口里的编码', async () => {
    await mountAndEdit();

    const cells = [...document.querySelectorAll('.ant-table-tbody .ant-tag')];
    expect(cells.map((node) => node.textContent?.trim())).toEqual(['notification-center.email']);
    const options = [...document.querySelectorAll('[data-field="channels"] .ant-checkbox-wrapper')];
    expect(options.map((node) => node.textContent?.trim())).toEqual([
      'notification-center.inbox',
      'notification-center.email',
      'Webhook',
      'bot.channel',
    ]);
  });
});

describe('alert rule silence time', () => {
  it('shows the saved silence time in local time when editing a rule', async () => {
    await mountAndEdit();

    expect(silencedUntilInput().value).toBe(dayjs(SILENCED_UNTIL).format('YYYY-MM-DD HH:mm:ss'));
  });

  it('saves the picked silence time with its time zone offset', async () => {
    await mountAndEdit();

    const { sent, shown } = await pickDayAndSave('2026-12-20');

    expect(shown.startsWith('2026-12-20 ')).toBe(true);
    // 后端把不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    expect(sent).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(sent).format('YYYY-MM-DD HH:mm:ss')).toBe(shown);
  });

  it('shows and saves the silence time in the interface time zone like the list', async () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    await mountAndEdit();

    // 列表的静默截止列和编辑框里的选择器显示同一个钟点。
    expect(document.querySelector('.ant-table-tbody')!.textContent).toContain(
      '2026-12-09 17:30:47',
    );
    expect(silencedUntilInput().value).toBe('2026-12-09 17:30:47');

    const { sent, shown } = await pickDayAndSave('2026-12-20');

    expect(shown).toBe('2026-12-20 17:30:47');
    expect(sent).toBe('2026-12-20T17:30:47+14:00');
  });
});
