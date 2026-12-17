import type { MockInstance } from 'vitest';

import type { Slots } from 'vue';

import type { JobCenterApi } from '#/api/job-center';

import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import JobsPage from '../index.vue';

const api = vi.hoisted(() => ({
  access: new Set<string>(),
  environments: vi.fn(),
  jobs: vi.fn(),
  options: vi.fn(),
  push: vi.fn(),
  trigger: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.access.has(code)),
  }),
}));
vi.mock('#/api/job-center', () => ({
  deleteJobApi: vi.fn(),
  getJobOptionsApi: api.options,
  getJobsApi: api.jobs,
  getTaskEnvironmentOptionsApi: api.environments,
  setJobStatusApi: vi.fn(),
  triggerJobApi: api.trigger,
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/utils/complete-list-filter-fields', () => ({ completeListFilterFields: () => [] }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('../editor-drawer.vue', () => ({ default: { render: () => null } }));
vi.mock('../alert-rule-drawer.vue', () => ({ default: { render: () => null } }));

function jobOf(overrides: Partial<JobCenterApi.Job>): JobCenterApi.Job {
  return {
    apiTriggerEnabled: false,
    blockStrategy: 'serial',
    code: 'sync',
    createdAt: '',
    createdBy: '0',
    createdByName: '',
    cronExpression: '',
    environmentId: 'env-prod',
    environmentName: 'Production',
    handlerType: 'http',
    id: '7',
    intervalSeconds: 0,
    lastTriggeredAt: '',
    name: 'Sync',
    nextTriggerAt: '',
    routeStrategy: 'round_robin',
    status: 'enabled',
    timezone: 'Asia/Shanghai',
    triggerType: 'none',
    updatedAt: '',
    updatedBy: '0',
    updatedByName: '',
    ...overrides,
  };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountJobs(jobs: JobCenterApi.Job[]) {
  api.jobs.mockResolvedValue({ items: jobs, total: jobs.length });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(JobsPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function button(text: string, root: ParentNode = document) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === text,
  );
}

async function click(text: string, root: ParentNode = document) {
  const target = button(text, root);
  expect(target, text).toBeDefined();
  target!.click();
  await flush();
}

async function openTriggerDialog(params: string) {
  await click('task-center.jobs.trigger', document.querySelector('.ant-table-tbody')!);
  const textarea = document.querySelector<HTMLTextAreaElement>('.ant-modal textarea')!;
  textarea.value = params;
  textarea.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

let messageSuccess: MockInstance<typeof message.success>;
let messageWarning: MockInstance<typeof message.warning>;
beforeEach(() => {
  api.access.clear();
  api.access.add('job-center:job:trigger');
  api.access.add('open-api:token:list');
  api.environments.mockResolvedValue({
    items: [
      {
        code: 'prod',
        id: 'env-prod',
        isDefault: true,
        name: 'Production',
      },
      { code: 'edge', id: 'env-edge', isDefault: false, name: 'Edge' },
    ],
  });
  api.options.mockResolvedValue({ items: [] });
  api.trigger.mockResolvedValue({ executionId: '900' });
  messageSuccess = vi.spyOn(message, 'success').mockImplementation(() => ({}) as never);
  messageWarning = vi.spyOn(message, 'warning').mockImplementation(() => ({}) as never);
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('task job list', () => {
  it('filters jobs by the runtime environment they are routed to', async () => {
    await mountJobs([jobOf({ environmentName: 'Edge' })]);
    expect(document.querySelector('.ant-table-tbody')?.textContent).toContain('Edge');
    const environmentFilter = [
      ...document.querySelectorAll<HTMLElement>('main .ant-form-item'),
    ].find((item) => item.textContent?.includes('task-center.jobs.environment'))!;
    environmentFilter
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'Edge (edge)')!
      .click();
    await flush();

    await click('common.search');

    expect(api.jobs).toHaveBeenLastCalledWith(
      expect.objectContaining({ environmentId: 'env-edge', page: 1 }),
    );
  });

  it('triggers an unscheduled job manually with JSON parameters', async () => {
    await mountJobs([jobOf({ id: '7', triggerType: 'none' })]);

    await openTriggerDialog('{"date":"2026-12-01","full":true}');

    expect(api.trigger).toHaveBeenCalledWith('7', expect.any(String), {
      date: '2026-12-01',
      full: true,
    });
    expect(messageSuccess).toHaveBeenCalledWith('task-center.jobs.triggered');
  });

  it('refuses manual trigger parameters that are not a JSON object', async () => {
    await mountJobs([jobOf({ id: '7' })]);

    await openTriggerDialog('[1, 2]');

    expect(messageWarning).toHaveBeenCalledWith('task-center.validation.triggerParams');
    expect(api.trigger).not.toHaveBeenCalled();
  });

  it('shows delete alone when the account cannot manage API credentials', async () => {
    api.access.clear();
    api.access.add('job-center:job:delete');
    await mountJobs([jobOf({ apiTriggerEnabled: true })]);
    const row = document.querySelector('.ant-table-tbody .ant-table-row')!;
    expect(button('api-management.openManagement', row)).toBeUndefined();
    expect(button('task-center.jobs.delete', row)).toBeDefined();
    expect(button('common.more', row)).toBeUndefined();
  });

  it('links only API-triggered jobs to the API token management page', async () => {
    await mountJobs([
      jobOf({ apiTriggerEnabled: true, id: '7', name: 'Exposed' }),
      jobOf({ apiTriggerEnabled: false, id: '8', name: 'Internal' }),
    ]);
    const rows = [...document.querySelectorAll<HTMLElement>('.ant-table-tbody .ant-table-row')];
    const [exposed, internal] = rows;
    expect(button('task-center.jobs.delete', exposed)).toBeUndefined();
    expect(button('task-center.jobs.delete', internal)).toBeUndefined();
    expect(button('common.more', internal)).toBeUndefined();
    expect(button('api-management.openManagement', internal)).toBeUndefined();

    await click('api-management.openManagement', exposed);

    expect(api.push).toHaveBeenCalledWith('/api-management/tokens');
  });
});
