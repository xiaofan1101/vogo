import type { JobCenterApi } from '#/api/job-center';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ExecutionDetailDrawer from '../task-center/executions/detail-drawer.vue';

const api = vi.hoisted(() => ({ detail: vi.fn(), logs: vi.fn(), shardResult: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  getExecutionDetailApi: api.detail,
  getExecutionLogsApi: api.logs,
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

function shardOf(id: string, shardIndex: number) {
  return {
    agentId: '',
    agentName: '',
    currentAttempt: 1,
    error: '',
    executionId: 'E1',
    finishedAt: '',
    id,
    shardIndex,
    shardTotal: 2,
    startedAt: '',
    status: 'succeeded',
  };
}

function resultOf(id: string, shardIndex: number): JobCenterApi.ExecutionShardResult {
  return { result: { output: `output-of-${id}` }, shardId: id, shardIndex, status: 'succeeded' };
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('task execution detail drawer', () => {
  it('keeps the shard result that was opened last even if an earlier request answers later', async () => {
    const execution = {
      id: 'E1',
      jobCode: 'sync',
      jobName: 'sync',
      status: 'succeeded',
      triggerType: 'manual',
    } as JobCenterApi.Execution;
    api.detail.mockResolvedValue({
      ...execution,
      attempts: [],
      result: {},
      shards: [shardOf('S-A', 0), shardOf('S-B', 1)],
      triggerParams: {},
    });
    api.logs.mockResolvedValue({ hasMore: false, items: [], nextCursor: '', terminal: true });
    let answerFirst: (value: JobCenterApi.ExecutionShardResult) => void = () => {};
    api.shardResult
      .mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)))
      .mockResolvedValueOnce(resultOf('S-B', 1));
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
    const viewButtons = [...document.querySelectorAll<HTMLButtonElement>('button')].filter(
      (button) => button.textContent?.includes('task-center.executions.viewShardResult'),
    );
    expect(viewButtons).toHaveLength(2);
    viewButtons[0]!.click();
    await flush();
    viewButtons[1]!.click();
    await flush();
    answerFirst(resultOf('S-A', 0));
    await flush();
    expect(api.shardResult.mock.calls).toEqual([
      ['E1', 'S-A'],
      ['E1', 'S-B'],
    ]);
    const text = document.body.textContent ?? '';
    expect(text).toContain('output-of-S-B');
    expect(text).not.toContain('output-of-S-A');
  });
});
