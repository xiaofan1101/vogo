import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import EventsPanel from '../events-panel.vue';

const api = vi.hoisted(() => ({ cancel: vi.fn(), events: vi.fn(), rules: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  cancelAlertEventApi: api.cancel,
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

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('task alert event cancel', () => {
  it('cancels a queued delivery from the task center', async () => {
    api.rules.mockResolvedValue({ items: [], total: 0 });
    api.events.mockResolvedValue({
      items: [
        {
          channel: 'email',
          createdAt: '',
          errorMessage: '',
          eventType: 'failed',
          executionId: '9',
          id: '42',
          jobCode: 'sync',
          jobId: '1',
          jobName: '同步',
          receiver: 'a@b.c',
          retryCount: 0,
          ruleId: '3',
          ruleName: '失败告警',
          scheduledAt: '',
          sentAt: '',
          status: 'queued',
        },
      ],
      total: 1,
    });
    api.cancel.mockResolvedValue({});
    vi.spyOn(Modal, 'confirm').mockImplementation((config: any) => {
      void config.onOk();
      return { destroy: vi.fn(), update: vi.fn() };
    });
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

    const button = [...host.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === 'task-center.alertEvents.cancel',
    );
    expect(button).toBeDefined();
    button!.click();
    await flush();
    expect(api.cancel).toHaveBeenCalledWith('42');
  });
});
