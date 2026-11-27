import type { JobCenterApi } from '#/api/job-center';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ExecutionDetailDrawer from '../task-center/executions/detail-drawer.vue';

const api = vi.hoisted(() => ({
  detail: vi.fn(),
  logs: vi.fn(),
  shardAttempts: vi.fn(),
  shardResult: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  getExecutionDetailApi: api.detail,
  getExecutionLogsApi: api.logs,
  getExecutionShardAttemptsApi: api.shardAttempts,
  getExecutionShardResultApi: api.shardResult,
  subscribeExecutionLogsApi: () => new Promise(() => {}),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function shardOf(id: string, shardIndex: number, attemptCount: number) {
  return {
    agentId: '',
    agentName: '',
    attemptCount,
    currentAttempt: attemptCount,
    error: '',
    executionId: 'E1',
    finishedAt: '',
    id,
    shardIndex,
    shardTotal: 2,
    startedAt: '',
    status: 'failed',
  };
}

function attemptOf(shardId: string, attemptNo: number): JobCenterApi.ExecutionAttempt {
  return {
    agentId: '',
    attemptNo,
    dispatchedAt: '',
    durationMs: 0,
    error: `error-of-${shardId}-${attemptNo}`,
    executionId: 'E1',
    finishedAt: '',
    id: `${shardId}-${attemptNo}`,
    shardId,
    startedAt: '',
    status: 'failed',
  };
}

function pageOf(shardId: string, from: number, to: number, total: number) {
  const items: JobCenterApi.ExecutionAttempt[] = [];
  for (let attemptNo = from; attemptNo <= to; attemptNo++)
    items.push(attemptOf(shardId, attemptNo));
  return { items, total };
}

async function mountDrawer() {
  const execution = {
    id: 'E1',
    jobCode: 'sync',
    jobName: 'sync',
    status: 'failed',
    triggerType: 'manual',
  } as JobCenterApi.Execution;
  // 详情每个分片只带最近几次尝试，尝试总数随分片返回。
  api.detail.mockResolvedValue({
    ...execution,
    attempts: [23, 24, 25]
      .map((attemptNo) => attemptOf('S-A', attemptNo))
      .concat(attemptOf('S-B', 1)),
    result: {},
    shards: [shardOf('S-A', 0, 25), shardOf('S-B', 1, 1)],
    triggerParams: {},
  });
  api.logs.mockResolvedValue({ hasMore: false, items: [], nextCursor: '', terminal: true });
  const open = ref(false);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () =>
        h(ExecutionDetailDrawer, {
          execution,
          open: open.value,
          'onUpdate:open': (value: boolean) => (open.value = value),
        }),
    }),
  );
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  open.value = true;
  await flush();
  const shardsHeader = [...document.querySelectorAll<HTMLElement>('.ant-collapse-header')].find(
    (header) => header.textContent?.includes('task-center.executions.shards'),
  );
  expect(shardsHeader).toBeDefined();
  shardsHeader!.click();
  await flush();
  const viewButtons = [...document.querySelectorAll<HTMLButtonElement>('button')].filter((button) =>
    button.textContent?.includes('task-center.executions.viewAllAttempts'),
  );
  expect(viewButtons).toHaveLength(2);
  return viewButtons;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('task execution shard attempts', () => {
  it('pages through all attempts of one shard on demand', async () => {
    api.shardAttempts
      .mockResolvedValueOnce(pageOf('S-A', 1, 20, 25))
      .mockResolvedValueOnce(pageOf('S-A', 21, 25, 25));
    const [viewRetried] = await mountDrawer();
    expect(api.shardAttempts).not.toHaveBeenCalled();
    viewRetried!.click();
    await flush();
    expect(api.shardAttempts.mock.calls).toEqual([['E1', 'S-A', { page: 1, pageSize: 20 }]]);
    expect(document.body.textContent).toContain('error-of-S-A-1');
    const nextPage = document.querySelector<HTMLElement>('.ant-modal .ant-pagination-item-2');
    expect(nextPage).not.toBeNull();
    nextPage!.click();
    await flush();
    expect(api.shardAttempts.mock.calls[1]).toEqual(['E1', 'S-A', { page: 2, pageSize: 20 }]);
    const text = document.body.textContent ?? '';
    expect(text).toContain('error-of-S-A-21');
    expect(text).not.toContain('error-of-S-A-20');
  });

  it('keeps the shard opened last even if an earlier attempts page answers later', async () => {
    let answerFirst: (value: ReturnType<typeof pageOf>) => void = () => {};
    api.shardAttempts
      .mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)))
      .mockResolvedValueOnce(pageOf('S-B', 1, 1, 1));
    const [viewRetried, viewSingle] = await mountDrawer();
    viewRetried!.click();
    await flush();
    viewSingle!.click();
    await flush();
    answerFirst(pageOf('S-A', 1, 20, 25));
    await flush();
    const modalText = [...document.querySelectorAll('.ant-modal')]
      .map((modal) => modal.textContent ?? '')
      .join('');
    expect(modalText).toContain('error-of-S-B-1');
    expect(modalText).not.toContain('error-of-S-A-1');
  });
});
