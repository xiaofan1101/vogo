import type { Slots } from 'vue';

import type { JobCenterApi } from '#/api/job-center';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import JobsPage from '../index.vue';

const api = vi.hoisted(() => ({ jobs: vi.fn(), remove: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/job-center', () => ({
  deleteJobApi: api.remove,
  getJobOptionsApi: vi.fn(async () => ({ items: [] })),
  getJobsApi: api.jobs,
  getTaskEnvironmentOptionsApi: vi.fn(async () => ({ items: [] })),
  setJobStatusApi: vi.fn(),
  triggerJobApi: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/utils/complete-list-filter-fields', () => ({ completeListFilterFields: () => [] }));
// 声明事件，免得 @change 落到根元素上，被表格勾选框冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('../editor-drawer.vue', () => ({ default: { render: () => null } }));
vi.mock('../alert-rule-drawer.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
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

function job(id: string, name: string) {
  return {
    code: `job_${id}`,
    handlerType: 'http',
    id,
    name,
    status: 'enabled',
    triggerType: 'none',
  } as JobCenterApi.Job;
}

function button(root: ParentNode, label: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

// 单条删除后，已经不存在的行不能留在勾选里，否则之后的批量操作会带上它们整批失败。
describe('job single delete', () => {
  it('clears the batch selection after deleting a single row', async () => {
    const sync = job('1', 'Sync');
    const report = job('2', 'Report');
    api.jobs.mockResolvedValue({ items: [sync, report], total: 2 });
    api.remove.mockResolvedValue({});
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountPage();

    for (const checkbox of document.querySelectorAll<HTMLInputElement>(
      '.ant-table-tbody .ant-checkbox-input',
    )) {
      checkbox.click();
      await flush();
    }
    expect(document.body.textContent).toContain('operations.common.selectedCount:{"count":2}');

    api.jobs.mockResolvedValue({ items: [report], total: 1 });
    const syncRow = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].find(
      (row) => row.textContent?.includes('Sync'),
    )!;
    button(syncRow, 'task-center.jobs.delete').click();
    await flush();

    expect(api.remove).toHaveBeenCalledExactlyOnceWith(['1']);
    expect(document.body.textContent).toContain('operations.common.selectedCount:{"count":0}');
    expect(document.querySelectorAll('.ant-table-tbody .ant-checkbox-checked')).toHaveLength(0);
    expect(button(document, 'operations.common.batchDelete').disabled).toBe(true);
  });
});
