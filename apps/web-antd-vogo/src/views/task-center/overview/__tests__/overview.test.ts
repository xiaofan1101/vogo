import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, expect, it, vi } from 'vitest';

import OverviewPage from '../index.vue';

const api = vi.hoisted(() => ({ access: vi.fn(), get: vi.fn(), records: vi.fn(), push: vi.fn() }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.access }) }));
vi.mock('#/api/job-center', () => ({
  getJobCenterOverviewApi: api.get,
  getExecutionsApi: api.records,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    render(this: { $slots: { default: () => unknown[] } }) {
      return this.$slots.default();
    },
  },
}));
const cleanup: (() => void)[] = [];
const windowBounds = {
  createdFrom: '2026-12-01T00:00:00+08:00',
  createdTo: '2026-12-02T00:00:00+08:00',
};

async function mount(allowed: boolean, success: number) {
  api.access.mockImplementation(
    (codes: string[]) => allowed && codes.includes('job-center:execution:list'),
  );
  api.get.mockResolvedValue({
    agentCount: 2,
    onlineAgentCount: 1,
    jobCount: 2,
    enabledJobCount: 1,
    queuedExecutionCount: 7,
    runningExecutionCount: 1,
    todayExecutionCount: 16,
    todaySuccessCount: success,
    todayFailedCount: success ? 1 : 0,
    todayTimedOutCount: success ? 2 : 0,
    todayFrom: windowBounds.createdFrom,
    todayTo: windowBounds.createdTo,
    trend: [],
    failureRanking: [],
  });
  api.records.mockImplementation(async ({ status }) => ({
    items:
      status === 'queued' ? [{ id: '900000000000001234', jobName: 'waiting', queuedMs: 3000 }] : [],
    total: 0,
  }));
  const app = createApp({ render: () => h(OverviewPage) });
  const host = document.createElement('div');
  document.body.append(host);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  for (let i = 0; i < 6; i++) await nextTick();
  return host;
}

afterEach(() => {
  cleanup.splice(0).forEach((f) => f());
  vi.clearAllMocks();
});

it('excludes queued and cancelled executions from the denominator and keeps timeout filters exact', async () => {
  const host = await mount(true, 3);
  expect(host.textContent).toContain('50%');
  expect(api.records).toHaveBeenCalledWith({ page: 1, pageSize: 1, status: 'queued' });
  const oldest = [...host.querySelectorAll('button')].find((b) =>
    b.textContent?.includes('waiting'),
  );
  expect(oldest).toBeDefined();
  oldest!.click();
  expect(api.push).toHaveBeenCalledWith({
    path: '/task-center/executions',
    query: { executionId: '900000000000001234' },
  });
  expect(api.records).toHaveBeenCalledWith(
    expect.objectContaining({ ...windowBounds, status: 'abnormal' }),
  );
  host.querySelector<HTMLButtonElement>('button[data-status="timed_out"]')!.click();
  expect(api.push).toHaveBeenCalledWith({
    path: '/task-center/executions',
    query: { ...windowBounds, status: 'timed_out' },
  });
});

it('does not request records with overview-only access and distinguishes no outcomes from zero success', async () => {
  const host = await mount(false, 0);
  expect(host.textContent).toContain('—');
  expect(host.textContent).not.toContain('0%');
  expect(api.records).not.toHaveBeenCalled();
  expect(host.querySelector('button[data-status="timed_out"]')).toBeNull();
});
