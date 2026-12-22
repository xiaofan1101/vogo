import { afterEach, describe, expect, it, vi } from 'vitest';

import { subscribeExecutionLogsApi } from '#/api/job-center';
import { subscribeInboxApi } from '#/api/notification-center/notice';

vi.mock('#/api/request', () => ({ apiBaseURL: '/api', requestClient: {} }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'en-US' } } }));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function switchAccount() {
  const prefix = location.protocol === 'https:' ? '__Host-vogo' : 'vogo-dev';
  vi.spyOn(document, 'cookie', 'get').mockReturnValue(`${prefix}-admin-csrf=second`);
}

describe.each([
  {
    name: 'inbox',
    event: 'inbox',
    subscribe: (listener: () => void, signal: AbortSignal) =>
      subscribeInboxApi(listener, signal, listener),
  },
  {
    name: 'execution logs',
    event: 'snapshot',
    subscribe: (listener: () => void, signal: AbortSignal) =>
      subscribeExecutionLogsApi('E1', listener, signal),
  },
])('$name session ownership', ({ event, subscribe }) => {
  it('does not connect a stale tab with the new account cookie', async () => {
    switchAccount();
    const call = vi.fn();
    vi.stubGlobal('fetch', call);
    await expect(subscribe(vi.fn(), new AbortController().signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(call).not.toHaveBeenCalled();
  });

  it('cancels the reader when the account changes during a split event', async () => {
    const cancel = vi.fn();
    const encoder = new TextEncoder();
    let index = 0;
    const read = vi.fn(async () => {
      index += 1;
      if (index === 1) return { done: false, value: encoder.encode('event: ') };
      if (index === 2) {
        switchAccount();
        return { done: false, value: encoder.encode(`${event}\n\n`) };
      }
      return { done: true };
    });
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: true, body: { getReader: () => ({ cancel, read }) } })),
    );
    const listener = vi.fn();
    await expect(subscribe(listener, new AbortController().signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(listener).not.toHaveBeenCalled();
    expect(cancel).toHaveBeenCalledOnce();
  });

  it('stops dispatching buffered events after a session change', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(`event: ${event}\n\nevent: ${event}\n\n`)),
    );
    const listener = vi.fn(switchAccount);
    await expect(subscribe(listener, new AbortController().signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(listener).toHaveBeenCalledOnce();
  });
});
