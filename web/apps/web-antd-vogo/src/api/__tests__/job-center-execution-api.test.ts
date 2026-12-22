import { afterEach, describe, expect, it, vi } from 'vitest';

import { getExecutionShardResultApi, subscribeExecutionLogsApi } from '#/api/job-center';

const client = vi.hoisted(() => ({ get: vi.fn(async () => ({})), post: vi.fn(async () => ({})) }));
vi.mock('#/api/request', () => ({ apiBaseURL: 'https://vogo.test/api', requestClient: client }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: 'access-token' }) }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'en-US' } } }));

function eventStream(chunks: string[]) {
  const encoder = new TextEncoder();
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe('job center execution API', () => {
  it('subscribes to the execution log event stream and reports each snapshot event', async () => {
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) => ({
      body: eventStream([
        'event: snapshot\ndata: {}\n\n: keep-alive\n\nevent: snap',
        'shot\ndata: {}\n\n',
      ]),
      ok: true,
      status: 200,
    }));
    vi.stubGlobal('fetch', fetchMock);
    const onSnapshot = vi.fn();
    const controller = new AbortController();

    await expect(subscribeExecutionLogsApi('E1', onSnapshot, controller.signal)).rejects.toThrow(
      'closed unexpectedly',
    );

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe(
      'https://vogo.test/api/admin/job-center/executions/logs/stream?executionId=E1',
    );
    expect(init.credentials).toBe('same-origin');
    expect(init.headers).toEqual({
      Accept: 'text/event-stream',
      'Accept-Language': 'en-US',
    });
    expect(init.signal).toBe(controller.signal);
    expect(onSnapshot).toHaveBeenCalledTimes(2);
  });

  it('fails the subscription when the server refuses the stream', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ body: eventStream(['event: snapshot\n\n']), ok: false, status: 403 })),
    );
    const onSnapshot = vi.fn();

    await expect(
      subscribeExecutionLogsApi('E1', onSnapshot, new AbortController().signal),
    ).rejects.toThrow('403');
    expect(onSnapshot).not.toHaveBeenCalled();
  });

  it('reads the full output of one shard on demand', async () => {
    await getExecutionShardResultApi('E1', 'S-2');

    expect(client.get).toHaveBeenCalledWith('/admin/job-center/executions/shard-result', {
      params: { executionId: 'E1', shardId: 'S-2' },
    });
  });
});
