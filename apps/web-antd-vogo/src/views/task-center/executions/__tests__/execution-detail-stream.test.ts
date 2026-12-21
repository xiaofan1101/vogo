import type { JobCenterApi } from '#/api/job-center';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ExecutionDetailDrawer from '../detail-drawer.vue';

const api = vi.hoisted(() => ({ detail: vi.fn(), logs: vi.fn(), subscribe: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  getExecutionDetailApi: api.detail,
  getExecutionLogsApi: api.logs,
  getExecutionShardAttemptsApi: vi.fn(),
  getExecutionShardResultApi: vi.fn(),
  subscribeExecutionLogsApi: api.subscribe,
}));

const execution = {
  id: 'E1',
  jobCode: 'sync',
  jobName: 'sync',
  status: 'running',
  triggerType: 'manual',
} as JobCenterApi.Execution;

function detailOf(
  status: JobCenterApi.Execution['status'],
  result: Record<string, unknown> = {},
): JobCenterApi.ExecutionDetail {
  return { ...execution, attempts: [], result, shards: [], status };
}

function logOf(shardIndex: number, attemptNo: number, seq: string): JobCenterApi.ExecutionLog {
  return {
    attemptNo,
    content: `line ${shardIndex}:${attemptNo}:${seq}`,
    level: 'info',
    loggedAt: '',
    seq,
    shardIndex,
    stream: 'stdout',
  };
}

function logPage(
  items: JobCenterApi.ExecutionLog[],
  nextCursor: string,
  terminal: boolean,
): JobCenterApi.ExecutionLogResult {
  return { hasMore: false, items, nextCursor, terminal };
}

interface Subscription {
  onSnapshot: () => void;
  signal: AbortSignal;
}

const cleanup: (() => void)[] = [];
const subscriptions: Subscription[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await vi.advanceTimersByTimeAsync(0);
  }
}

async function openDrawer() {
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
  return open;
}

function logLines() {
  return [...document.querySelectorAll('.log-line')].map((line) => line.textContent ?? '');
}

beforeEach(() => {
  vi.useFakeTimers();
  api.subscribe.mockImplementation(
    (_id: string, onSnapshot: () => void, signal: AbortSignal) =>
      new Promise(() => subscriptions.push({ onSnapshot, signal })),
  );
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  subscriptions.splice(0);
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('task execution detail live updates', () => {
  it.each(['detail', 'logs'] as const)('retries only the failed %s request', async (part) => {
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs.mockResolvedValue(logPage([logOf(0, 1, '1')], 'cursor', false));
    api[part].mockRejectedValueOnce(new Error('timeout'));
    await openDrawer();
    expect(document.body.textContent).toContain(`task-center.executions.${part}Failed`);
    expect(document.querySelector('.ant-typography-copy')).not.toBeNull();
    expect(logLines()).toHaveLength(part === 'detail' ? 1 : 0);
    document.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    await vi.advanceTimersByTimeAsync(1100);
    await flush();
    expect(api[part]).toHaveBeenCalledTimes(2);
    expect(api[part === 'logs' ? 'detail' : 'logs']).toHaveBeenCalledTimes(1);
    expect(logLines()).toHaveLength(1);
    expect(document.body.textContent).not.toContain(`task-center.executions.${part}Failed`);
  });
  it('filters retained logs without discarding incoming pages while scrolling is paused', async () => {
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs
      .mockResolvedValueOnce(
        logPage([logOf(0, 1, '1'), { ...logOf(1, 1, '2'), level: 'error' }], 'first', false),
      )
      .mockResolvedValueOnce(logPage([{ ...logOf(1, 1, '3'), stream: 'stderr' }], 'second', false));
    await openDrawer();
    const viewer = document.querySelector<HTMLElement>('.log-viewer')!;
    Object.defineProperty(viewer, 'scrollHeight', { value: 320 });
    const controls = document.querySelectorAll<HTMLInputElement>(
      '.log-filters input[type=checkbox]',
    );
    controls[1]!.click();
    controls[0]!.click();
    await flush();
    expect(logLines()).toHaveLength(1);
    subscriptions[0]!.onSnapshot();
    await vi.advanceTimersByTimeAsync(1100);
    expect(logLines()).toHaveLength(2);
    expect(viewer.scrollTop).not.toBe(320);
    const keyword = document.querySelector<HTMLInputElement>('.log-filters input.ant-input')!;
    keyword.value = 'LINE 1:1:3';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    expect(logLines()).toHaveLength(1);
    expect(logLines()[0]).toContain('line 1:1:3');
    controls[1]!.click();
    await flush();
    expect(viewer.scrollTop).toBe(320);
  });

  it('refreshes detail and new logs on pushed changes at most once per second', async () => {
    api.detail
      .mockResolvedValueOnce(detailOf('running'))
      .mockResolvedValueOnce(detailOf('succeeded', { rows: 42 }));
    api.logs
      .mockResolvedValueOnce(logPage([logOf(0, 1, '1')], 'cursor-1', false))
      .mockResolvedValueOnce(logPage([logOf(0, 1, '2')], 'cursor-2', true));
    await openDrawer();
    expect(api.subscribe).toHaveBeenCalledWith('E1', expect.any(Function), expect.any(AbortSignal));
    expect(api.logs.mock.calls).toEqual([['E1', undefined]]);
    expect(document.body.textContent).not.toContain('task-center.executions.logEnded');

    subscriptions[0]!.onSnapshot();
    subscriptions[0]!.onSnapshot();
    await vi.advanceTimersByTimeAsync(500);
    expect(api.detail).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(600);
    await flush();

    expect(api.detail).toHaveBeenCalledTimes(2);
    expect(api.logs.mock.calls).toEqual([
      ['E1', undefined],
      ['E1', 'cursor-1'],
    ]);
    expect(logLines()).toEqual(['[0:1]line 0:1:1', '[0:1]line 0:1:2']);
    expect(document.body.textContent).toContain('task-center.status.succeeded');
    expect(document.body.textContent).toContain('task-center.executions.logEnded');
    [...document.querySelectorAll<HTMLElement>('.ant-collapse-header')]
      .find((header) => header.textContent?.includes('task-center.executions.result'))!
      .click();
    await flush();
    expect(document.querySelector('.ant-collapse-content pre')?.textContent).toContain(
      '"rows": 42',
    );
  });

  it('stops listening for changes once the drawer is closed', async () => {
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs.mockResolvedValue(logPage([], '', false));
    const open = await openDrawer();
    const [subscription] = subscriptions;
    expect(subscription!.signal.aborted).toBe(false);

    open.value = false;
    await flush();
    subscription!.onSnapshot();
    await vi.advanceTimersByTimeAsync(5000);

    expect(subscription!.signal.aborted).toBe(true);
    expect(api.detail).toHaveBeenCalledTimes(1);
  });

  it('polls every two seconds when the push stream is unavailable', async () => {
    api.subscribe.mockRejectedValue(new Error('stream closed'));
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs.mockResolvedValue(logPage([], '', false));
    await openDrawer();
    expect(document.body.textContent).toContain('task-center.executions.pollingFallback');
    expect(api.detail).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(2000);
    await flush();
    expect(api.detail).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(2000);
    await flush();
    expect(api.detail).toHaveBeenCalledTimes(3);
  });

  it('keeps each remaining log line in place when the oldest lines are trimmed', async () => {
    // 抽屉最多保留 4 MiB 字符的日志；第一行接近上限，下一次推送后它被丢弃。
    const oldest = { ...logOf(0, 1, '1'), content: 'a'.repeat(4 * 1024 * 1024 - 100) };
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs
      .mockResolvedValueOnce(logPage([oldest, logOf(1, 1, '1')], 'cursor-1', false))
      .mockResolvedValueOnce(
        logPage([{ ...logOf(0, 2, '1'), content: 'c'.repeat(200) }], 'cursor-2', false),
      );
    await openDrawer();
    const secondShardLine = document.querySelectorAll('.log-line')[1];
    expect(secondShardLine?.textContent).toBe('[1:1]line 1:1:1');

    subscriptions[0]!.onSnapshot();
    await vi.advanceTimersByTimeAsync(1000);
    await flush();

    const lines = document.querySelectorAll('.log-line');
    expect(lines).toHaveLength(2);
    expect(lines[0]).toBe(secondShardLine);
    expect(lines[0]?.textContent).toBe('[1:1]line 1:1:1');
    expect(lines[1]?.textContent).toBe(`[0:2]${'c'.repeat(200)}`);
    expect(document.body.textContent).toContain('task-center.executions.logsTrimmed');
  });

  it('stops listening for changes when the page is left with the drawer open', async () => {
    api.detail.mockResolvedValue(detailOf('running'));
    api.logs.mockResolvedValue(logPage([], '', false));
    await openDrawer();
    const [subscription] = subscriptions;

    cleanup.splice(0).forEach((dispose) => dispose());

    expect(subscription!.signal.aborted).toBe(true);
  });
});
