import type { Slots } from 'vue';

import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  bundleFileName,
  formatPercent,
  formatSampleValue,
  layoutFlame,
  shortFunctionName,
  stackTitle,
  windowSummary,
} from '#/components/profiling/options';

import ServerProfilingPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  analysis: vi.fn(),
  collect: vi.fn(),
  delete: vi.fn(),
  download: vi.fn(),
  list: vi.fn(),
  saveDownload: vi.fn(),
  targets: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.includes('server-center:profiling:delete'),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/profiling', () => ({
  collectProfilingApi: mocks.collect,
  deleteProfilingApi: mocks.delete,
  downloadProfilingApi: mocks.download,
  getProfilingAnalysisApi: mocks.analysis,
  getProfilingListApi: mocks.list,
  getProfilingTargetsApi: mocks.targets,
}));
vi.mock('#/utils/stored-file-download', () => ({ saveStoredFileDownload: mocks.saveDownload }));

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const cleanup: (() => void)[] = [];

function item(overrides: Record<string, unknown> = {}) {
  return {
    createdAt: '2026-12-07T08:00:00Z',
    createdByName: 'admin',
    deadline: '2026-12-07T08:04:30Z',
    error: '',
    expiresAt: '2026-12-14T08:00:00Z',
    finishedAt: '2026-12-07T08:00:31Z',
    id: '9001',
    profileTypes: ['cpu', 'heap', 'goroutine'],
    seconds: 30,
    size: 2048,
    startedAt: '2026-12-07T08:00:01Z',
    status: 'done',
    targetId: '3',
    targetName: 'vogo-0 #3',
    ...overrides,
  };
}

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mountApp() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ServerProfilingPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

async function mountPage() {
  mountApp();
  await flush();
}

function buttons(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].filter(
    (button) => button.textContent?.trim() === text,
  );
}

function openModal() {
  return [...document.querySelectorAll<HTMLElement>('.ant-modal-wrap')].find(
    (wrap) => wrap.style.display !== 'none',
  )!;
}

beforeEach(() => {
  mocks.list.mockResolvedValue({ items: [item()] });
  mocks.targets.mockResolvedValue({
    items: [
      { current: true, detail: '10.0.0.3', id: '3', name: 'vogo-0 #3', online: true },
      { current: false, detail: '', id: '4', name: 'vogo-1 #4', online: false },
    ],
    maxSeconds: 120,
    minSeconds: 5,
    profileTypes: ['cpu', 'heap', 'goroutine', 'mutex', 'block'],
    seconds: 30,
  });
  mocks.collect.mockResolvedValue({ id: '9002' });
  mocks.delete.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('server performance diagnostics', () => {
  it('keeps the batch delete control disabled until rows are selected', async () => {
    await mountPage();
    const batch = () => buttons('operations.common.batchDelete')[0];
    expect(batch()?.disabled).toBe(true);
    document.querySelector<HTMLInputElement>('tbody input[type=checkbox]')!.click();
    await flush();
    expect(batch()?.disabled).toBe(false);
    buttons('operations.common.clearSelection')[0]!.click();
    await flush();
    expect(batch()?.disabled).toBe(true);
  });
  it('lists each collection with its profile types, shared window, status and failure reason', async () => {
    mocks.list.mockResolvedValue({
      items: [
        item(),
        item({
          error: 'Agent 拒绝采集：profile queue is full',
          id: '9003',
          profileTypes: ['heap'],
          seconds: 0,
          status: 'failed',
        }),
      ],
    });

    await mountPage();

    expect(mocks.list).toHaveBeenCalledWith('server');
    const table = document.querySelector('.ant-table')!.textContent;
    expect(table).toContain('vogo-0 #3');
    expect(table).toContain('operations.profiling.profileTypeLabels.cpu');
    expect(table).toContain('operations.profiling.profileTypeLabels.goroutine');
    expect(table).toContain('operations.profiling.window:{"seconds":30}');
    expect(table).toContain('2.00 KB');
    const statuses = [...document.querySelectorAll('[data-test="profiling-status"]')].map((tag) =>
      tag.textContent?.trim(),
    );
    expect(statuses).toEqual([
      'operations.profiling.statuses.done',
      'operations.profiling.statuses.failed',
    ]);
    expect(document.querySelector('[data-test="profiling-error"]')?.textContent?.trim()).toBe(
      'Agent 拒绝采集：profile queue is full',
    );
    // 只有已完成的采集能查看和下载。
    expect(document.querySelectorAll('[data-test="profiling-view"]')).toHaveLength(1);
  });

  it('refreshes while a collection is still pending and stops once it finishes', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    mocks.list
      .mockResolvedValueOnce({ items: [item({ size: 0, status: 'pending' })] })
      .mockResolvedValue({ items: [item()] });

    mountApp();
    await vi.advanceTimersByTimeAsync(0);
    expect(mocks.list).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(3000);
    expect(mocks.list).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(10_000);
    expect(mocks.list).toHaveBeenCalledTimes(2);
  });

  it('shows view and download as soon as a collection starts and enables them when it finishes', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const blob = new Blob(['zip']);
    mocks.download.mockResolvedValue(blob);
    mocks.list
      .mockResolvedValueOnce({ items: [item({ size: 0, status: 'collecting' })] })
      .mockResolvedValue({ items: [item()] });
    const view = () => document.querySelector<HTMLButtonElement>('[data-test="profiling-view"]');
    const download = () => buttons('operations.common.download')[0];

    mountApp();
    await vi.advanceTimersByTimeAsync(0);
    for (const button of [view(), download()]) {
      expect(button?.disabled).toBe(true);
      expect(button?.title).toBe('operations.profiling.resultPending');
    }

    await vi.advanceTimersByTimeAsync(3000);
    expect(view()?.disabled).toBe(false);
    expect(download()?.disabled).toBe(false);
    download()!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(mocks.download).toHaveBeenCalledWith('server', '9001');
    expect(mocks.saveDownload).toHaveBeenCalledWith(
      blob,
      expect.stringMatching(/^vogo-0_3-\d{8}-\d{6}\.zip$/),
    );
  });

  it('collects the default profile types from the current instance in one request', async () => {
    await mountPage();

    buttons('operations.profiling.collect')[0]!.click();
    await flush();
    const checked = [
      ...openModal().querySelectorAll<HTMLInputElement>(
        '[data-test="profiling-profile-types"] input:checked',
      ),
    ].map((input) => input.value);
    expect(checked).toEqual(['cpu', 'heap', 'goroutine']);
    openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(mocks.targets).toHaveBeenCalledWith('server');
    expect(mocks.collect).toHaveBeenCalledWith('server', {
      profileTypes: ['cpu', 'heap', 'goroutine'],
      seconds: 30,
      targetId: '3',
    });
    expect(mocks.list).toHaveBeenCalledTimes(2);
  });

  it('sends no duration when only snapshots are selected', async () => {
    await mountPage();

    buttons('operations.profiling.collect')[0]!.click();
    await flush();
    for (const type of ['cpu']) {
      openModal()
        .querySelector<HTMLInputElement>(
          `[data-test="profiling-profile-types"] input[value="${type}"]`,
        )!
        .click();
    }
    await flush();
    expect(openModal().querySelector('[data-test="profiling-seconds"]')).toBeNull();
    openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(mocks.collect).toHaveBeenCalledWith('server', {
      profileTypes: ['heap', 'goroutine'],
      seconds: 0,
      targetId: '3',
    });
  });

  it('deletes a collection after confirmation', async () => {
    await mountPage();

    buttons('operations.common.delete')[0]!.click();
    await flush();
    document
      .querySelector<HTMLButtonElement>('.ant-modal-confirm-btns .ant-btn-dangerous')!
      .click();
    await flush();

    expect(mocks.delete).toHaveBeenCalledWith('server', ['9001']);
  });
});

describe('agent performance diagnostics', () => {
  it('adds the profiling panel for agents next to the runtime metrics', () => {
    const page = readFileSync(
      join(appRoot, 'src/views/agent-manager/diagnostics/index.vue'),
      'utf8',
    );
    expect(page).toContain('<ProfilingPanel scope="agent" />');
    expect(page).toContain("hasAccessByCodes(['agent-manager:profiling:list'])");
    expect(page).toContain("hasAccessByCodes(['agent-manager:diagnostic:list'])");
  });
});

describe('profiling formatting', () => {
  it('formats sample values by unit', () => {
    expect(formatSampleValue(1_500_000_000, 'nanoseconds')).toBe('1.50 s');
    expect(formatSampleValue(20_000_000, 'nanoseconds')).toBe('20 ms');
    expect(formatSampleValue(1500, 'nanoseconds')).toBe('1.50 µs');
    expect(formatSampleValue(2048, 'bytes')).toBe('2.00 KB');
    expect(formatSampleValue(-2048, 'bytes')).toBe('-2.00 KB');
    expect(formatPercent(1, 3)).toBe('33.3%');
    expect(formatPercent(1, 0)).toBe('0%');
  });

  it('shows the shared window only when a timed profile was collected', () => {
    expect(windowSummary({ profileTypes: ['heap', 'mutex'], seconds: 20 })).toBe(
      'operations.profiling.window:{"seconds":20}',
    );
    expect(windowSummary({ profileTypes: ['heap', 'goroutine'], seconds: 0 })).toBe('');
  });

  it('drops the package path from function names', () => {
    expect(shortFunctionName('vogo/internal/library/diagnostics.Collect')).toBe(
      'diagnostics.Collect',
    );
    expect(shortFunctionName('runtime.gcBgMarkWorker')).toBe('runtime.gcBgMarkWorker');
  });

  it('titles a goroutine stack by its first frame outside the runtime', () => {
    expect(
      stackTitle([
        'runtime.gopark (runtime/proc.go:462)',
        'runtime.chanrecv1 (runtime/chan.go:509)',
        'vogo/internal/library/diagnostics.serverLoop (internal/library/diagnostics/runner.go:40)',
      ]),
    ).toBe('diagnostics.serverLoop');
    expect(stackTitle(['runtime.gopark (runtime/proc.go:462)'])).toBe('runtime.gopark');
    expect(stackTitle([])).toBe('');
  });

  it('names downloads after the target and time', () => {
    const name = bundleFileName('server', {
      createdAt: '2026-12-07T08:00:00Z',
      targetId: '3',
      targetName: 'vogo-0 #3',
    });
    expect(name).toMatch(/^vogo-0_3-\d{8}-\d{6}\.zip$/);
    expect(
      bundleFileName('agent', { createdAt: '2026-12-07T08:00:00Z', targetId: '7', targetName: '' }),
    ).toMatch(/^agent-7-\d{8}-\d{6}\.zip$/);
  });

  it('lays out children left to right in proportion to their value', () => {
    const rects = layoutFlame({
      children: [
        { children: [{ name: 'c', value: 30 }], name: 'a', value: 60 },
        { name: 'b', value: 40 },
      ],
      name: 'total',
      value: 100,
    });

    expect(rects.map(({ depth, node, width, x }) => [node.name, depth, x, width])).toEqual([
      ['total', 0, 0, 1],
      ['a', 1, 0, 0.6],
      ['c', 2, 0, 0.3],
      ['b', 1, 0.6, 0.4],
    ]);
    expect(layoutFlame({ name: 'total', value: 0 })).toEqual([]);
  });
});
