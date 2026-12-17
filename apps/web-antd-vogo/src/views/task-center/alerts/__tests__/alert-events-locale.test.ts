import { createApp, h, nextTick } from 'vue';

import { i18n } from '@vben/locales';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import EventsPanel from '../events-panel.vue';

const api = vi.hoisted(() => ({ events: vi.fn(), rules: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', async () => {
  const locales = await import('@vben/locales');
  return { $t: locales.$t };
});
vi.mock('#/api/job-center', () => ({
  cancelAlertEventApi: vi.fn(),
  getAlertEventsApi: api.events,
  getAlertRulesApi: api.rules,
  retryAlertEventApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];
const previousLocale = i18n.global.locale.value;
// 只给表头用到的两个键准备译文，其余键按键名显示，不必为缺译文告警。
i18n.global.missingWarn = false;

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  i18n.global.locale.value = previousLocale;
  i18n.global.setLocaleMessage('zh-CN', {});
  i18n.global.setLocaleMessage('en-US', {});
  vi.clearAllMocks();
});

describe('task alert delivery records', () => {
  it('relabels table headers when the interface language changes', async () => {
    api.rules.mockResolvedValue({ items: [], total: 0 });
    api.events.mockResolvedValue({ items: [], total: 0 });
    i18n.global.setLocaleMessage('zh-CN', {
      'task-center': { alertEvents: { receiver: '接收人', rule: '规则' } },
    });
    i18n.global.setLocaleMessage('en-US', {
      'task-center': { alertEvents: { receiver: 'Receiver', rule: 'Rule' } },
    });
    i18n.global.locale.value = 'zh-CN';
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(EventsPanel, { jobs: [] }) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();
    const headerText = () => host.querySelector('.ant-table-thead')?.textContent ?? '';
    expect(headerText()).toContain('接收人');

    i18n.global.locale.value = 'en-US';
    await flush();

    expect(headerText()).toContain('Receiver');
    expect(headerText()).toContain('Rule');
    expect(headerText()).not.toContain('接收人');
  });
});
