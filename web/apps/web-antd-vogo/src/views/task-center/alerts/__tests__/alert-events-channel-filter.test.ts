import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import EventsPanel from '../events-panel.vue';

const api = vi.hoisted(() => ({ events: vi.fn(), rules: vi.fn(), push: vi.fn() }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  cancelAlertEventApi: vi.fn(),
  getAlertEventsApi: api.events,
  getAlertRulesApi: api.rules,
  retryAlertEventApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPanel() {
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
  return host;
}

function formItem(host: HTMLElement, label: string) {
  return [...host.querySelectorAll<HTMLElement>('.ant-form-item')].find(
    (item) => item.querySelector('.ant-form-item-label')?.textContent?.trim() === label,
  )!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  history.replaceState(null, '');
  vi.clearAllMocks();
});

describe('task alert delivery channel filter', () => {
  it('filters delivery records by the in-app inbox channel', async () => {
    api.rules.mockResolvedValue({ items: [], total: 0 });
    api.events.mockResolvedValue({ items: [], total: 0 });
    const host = await mountPanel();

    formItem(host, 'task-center.alertEvents.channel')
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const options = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
    expect(options.map((option) => option.textContent?.trim())).toEqual([
      'notification-center.inbox',
      'notification-center.email',
      'Webhook',
      'bot.channel',
    ]);
    options[0]!.click();
    await flush();
    host.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await flush();

    expect(api.events).toHaveBeenLastCalledWith(expect.objectContaining({ channel: 'inbox' }));
  });

  it('opens the exact execution from an alert without redelivering it', async () => {
    api.rules.mockResolvedValue({ items: [], total: 0 });
    api.events.mockResolvedValue({
      items: [{ id: '1', executionId: '9000000000313000001', status: 'failed', channel: 'inbox' }],
      total: 1,
    });
    const host = await mountPanel();
    const link = [...host.querySelectorAll<HTMLButtonElement>('tbody button')].find(
      (button) => button.textContent?.trim() === '9000000000313000001',
    );
    expect(link).toBeDefined();
    link?.click();
    expect(api.push).toHaveBeenCalledWith({
      path: '/task-center/executions',
      query: { executionId: '9000000000313000001' },
    });
  });

  it('names the channel of each delivery record the same way as the filter', async () => {
    api.rules.mockResolvedValue({ items: [], total: 0 });
    api.events.mockResolvedValue({
      items: [
        {
          channel: 'inbox',
          createdAt: '2026-12-08 09:00:00',
          errorMessage: '',
          eventType: 'failed',
          executionId: '501',
          id: '1',
          jobCode: 'nightly',
          jobId: '7',
          jobName: 'Nightly report',
          receiver: 'ops',
          retryCount: 0,
          ruleId: '3',
          ruleName: 'Failure alert',
          scheduledAt: '2026-12-08 09:00:00',
          sentAt: '',
          status: 'sent',
        },
      ],
      total: 1,
    });
    const host = await mountPanel();

    const headers = [...host.querySelectorAll<HTMLElement>('.ant-table-thead th')].map((cell) =>
      cell.textContent?.trim(),
    );
    const cells = host.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row td');
    expect(cells[headers.indexOf('task-center.alertEvents.channel')]?.textContent?.trim()).toBe(
      'notification-center.inbox',
    );
  });
});
