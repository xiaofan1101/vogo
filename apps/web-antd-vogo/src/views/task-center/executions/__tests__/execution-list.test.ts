import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import { i18n } from '@vben/locales';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getInclusiveFilterRange } from '#/utils/list-filters';

import ExecutionsPage from '../index.vue';

const route = vi.hoisted(() => ({
  path: '/task-center/executions',
  fullPath: '/task-center/executions',
  query: {} as Record<string, string>,
}));
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
const api = vi.hoisted(() => ({ executions: vi.fn(), options: vi.fn() }));
vi.mock('#/locales', async () => {
  const locales = await import('@vben/locales');
  return { $t: locales.$t };
});
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/api/job-center', () => ({
  cancelExecutionApi: vi.fn(),
  getExecutionsApi: api.executions,
  getJobOptionsApi: api.options,
  retryExecutionApi: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.default?.()]);
    },
  },
}));
const pickedRange: [string, string] = ['2026-12-01 08:00:00', '2026-12-02 18:30:00'];
vi.mock('#/components/history-range-picker.vue', () => ({
  default: {
    emits: ['update:value'],
    setup(
      _: unknown,
      { emit }: { emit: (event: 'update:value', value: [string, string]) => void },
    ) {
      return () =>
        h('button', { class: 'pick-range', onClick: () => emit('update:value', pickedRange) });
    },
  },
}));
vi.mock('../detail-drawer.vue', () => ({ default: { render: () => null } }));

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

async function mountExecutions() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ExecutionsPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function headerText() {
  return document.querySelector('.ant-table-thead')?.textContent ?? '';
}

beforeEach(() => {
  api.executions.mockResolvedValue({ items: [], total: 0 });
  api.options.mockResolvedValue({ items: [] });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  i18n.global.locale.value = previousLocale;
  i18n.global.setLocaleMessage('zh-CN', {});
  i18n.global.setLocaleMessage('en-US', {});
  vi.clearAllMocks();
  route.query = {};
  history.replaceState(null, '');
});

describe('task execution list', () => {
  it('restores the applied status and page after following a retry link', async () => {
    history.replaceState(
      {
        'taskList:executions': {
          filters: {
            filters: { status: 'failed', executionId: '', jobId: '901' },
            startedRange: pickedRange,
          },
          current: 3,
          pageSize: 10,
        },
      },
      '',
    );
    await mountExecutions();
    const [startedFrom, startedTo] = getInclusiveFilterRange(pickedRange)!;
    expect(api.executions).toHaveBeenCalledWith(
      expect.objectContaining({
        status: 'failed',
        jobId: '901',
        page: 3,
        pageSize: 10,
        startedFrom,
        startedTo,
      }),
    );
    expect(api.executions).toHaveBeenCalledTimes(1);
  });
  it('does not mark unsuccessful completions as successful', async () => {
    api.executions.mockResolvedValueOnce({
      items: ['failed', 'cancelled', 'timed_out'].map((status) => ({
        id: status,
        progress: 100,
        status,
        triggerType: 'manual',
        jobName: status,
        successShards: 0,
        failedShards: 1,
        totalShards: 1,
      })),
      total: 3,
    });
    await mountExecutions();
    expect(document.querySelectorAll('.ant-table-row')).toHaveLength(3);
    expect(document.querySelector('.ant-progress-status-success')).toBeNull();
  });

  it('leaves progress and shard totals blank when the source fields are hidden', async () => {
    api.executions.mockResolvedValueOnce({
      items: [
        {
          id: '19',
          jobName: 'restricted',
          status: 'failed',
          triggerType: 'manual',
          successShards: 1,
          totalShards: 2,
        },
      ],
      total: 1,
    });
    await mountExecutions();
    const row = document.querySelector('.ant-table-row')!;
    expect(row.textContent).toContain('restricted');
    expect(row.textContent).not.toMatch(/NaN|%|1 \/ 2/);
  });

  it('preserves the overview creation window and exact execution ID', async () => {
    route.query = {
      createdFrom: '2026-12-01T00:00:00+08:00',
      createdTo: '2026-12-02T00:00:00+08:00',
      status: 'timed_out',
      executionId: '9223372036854775806',
    };
    await mountExecutions();
    expect(api.executions).toHaveBeenCalledWith(
      expect.objectContaining({ ...route.query, page: 1 }),
    );
    expect(api.executions).toHaveBeenCalledTimes(1);
  });

  it('relabels table headers when the interface language changes', async () => {
    i18n.global.setLocaleMessage('zh-CN', {
      'task-center': { executions: { job: '任务', triggerType: '触发方式' } },
    });
    i18n.global.setLocaleMessage('en-US', {
      'task-center': { executions: { job: 'Job', triggerType: 'Trigger' } },
    });
    i18n.global.locale.value = 'zh-CN';
    await mountExecutions();
    expect(headerText()).toContain('任务');
    expect(headerText()).toContain('触发方式');

    i18n.global.locale.value = 'en-US';
    await flush();

    expect(headerText()).toContain('Job');
    expect(headerText()).toContain('Trigger');
    expect(headerText()).not.toContain('任务');
  });

  it('searches executions by trigger type and started time range', async () => {
    await mountExecutions();
    const triggerFilter = [...document.querySelectorAll<HTMLElement>('main .ant-form-item')].find(
      (item) =>
        item.querySelector('.ant-form-item-label')?.textContent?.trim() ===
        'task-center.executions.triggerType',
    )!;
    triggerFilter
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'task-center.options.trigger.parent')!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('.pick-range')!.click();
    await flush();

    [...document.querySelectorAll<HTMLButtonElement>('main button')]
      .find((button) => button.textContent?.trim() === 'common.search')!
      .click();
    await flush();

    const [startedFrom, startedTo] = getInclusiveFilterRange(pickedRange)!;
    expect(api.executions).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, startedFrom, startedTo, triggerType: 'parent' }),
    );
  });
});
