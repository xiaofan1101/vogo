import { afterEach, describe, expect, it, vi } from 'vitest';

import { InboxStreamError } from './inbox-stream';
import { subscribeInboxApi } from './notice';

vi.mock('#/api/request', () => ({ apiBaseURL: '/api', requestClient: {} }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: 'token' }) }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));

function streamResponse(chunks: string[]) {
  const encoder = new TextEncoder();
  const pending = [...chunks];
  return {
    body: {
      getReader: () => ({
        read: async () => {
          const chunk = pending.shift();
          return chunk === undefined
            ? { done: true, value: undefined }
            : { done: false, value: encoder.encode(chunk) };
        },
      }),
    },
    ok: true,
    status: 200,
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('subscribeInboxApi', () => {
  it('reports the HTTP status when the stream is refused', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ body: null, ok: false, status: 400 })),
    );

    const failure = await subscribeInboxApi(vi.fn(), new AbortController().signal).catch(
      (error: unknown) => error,
    );

    expect(failure).toBeInstanceOf(InboxStreamError);
    expect((failure as InboxStreamError).status).toBe(400);
  });

  it('signals ready and inbox events from the stream', async () => {
    // 事件可能被拆在多个数据块里，心跳注释不触发任何回调。
    const chunks = ['event: ready\ndata: {}\n\n', ': heartbeat\n\nevent: in', 'box\ndata: {}\n\n'];
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => streamResponse(chunks)),
    );
    const onMessage = vi.fn();
    const onReady = vi.fn();

    await subscribeInboxApi(onMessage, new AbortController().signal, onReady);

    expect(onReady).toHaveBeenCalledTimes(1);
    expect(onMessage).toHaveBeenCalledTimes(1);
  });
});
