import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  createInboxStreamLoop,
  INBOX_STREAM_REJECTED_RETRY_MS,
  INBOX_STREAM_RETRY_BASE_MS,
  INBOX_STREAM_RETRY_MAX_MS,
  InboxStreamError,
  inboxStreamRetryDelay,
  planInboxStreamReconnect,
} from './inbox-stream';

const highest = () => 1;
const lowest = () => 0;

describe('inbox stream reconnect plan', () => {
  it('stops reconnecting when the session is rejected', () => {
    expect(planInboxStreamReconnect(new DOMException('', 'AbortError'), 0, highest)).toEqual({
      kind: 'stop',
    });
    expect(planInboxStreamReconnect(new InboxStreamError(401), 0, highest)).toEqual({
      kind: 'stop',
    });
    expect(planInboxStreamReconnect(new InboxStreamError(403), 3, highest)).toEqual({
      kind: 'stop',
    });
  });

  it('waits a long time after the server refuses the stream', () => {
    // 推送连接过多等拒绝返回 400，不能按普通失败频繁重连。
    const plan = planInboxStreamReconnect(new InboxStreamError(400), 0, lowest);
    expect(plan).toEqual({ delay: INBOX_STREAM_REJECTED_RETRY_MS / 2, kind: 'retry' });
  });

  it('backs off exponentially with jitter and a 60 second cap', () => {
    expect(inboxStreamRetryDelay(0, highest)).toBe(INBOX_STREAM_RETRY_BASE_MS);
    expect(inboxStreamRetryDelay(0, lowest)).toBe(INBOX_STREAM_RETRY_BASE_MS / 2);
    expect(inboxStreamRetryDelay(2, highest)).toBe(INBOX_STREAM_RETRY_BASE_MS * 4);
    expect(inboxStreamRetryDelay(20, highest)).toBe(INBOX_STREAM_RETRY_MAX_MS);
    expect(inboxStreamRetryDelay(2000, lowest)).toBe(INBOX_STREAM_RETRY_MAX_MS / 2);
    expect(planInboxStreamReconnect(new TypeError('network'), 1, highest)).toEqual({
      delay: INBOX_STREAM_RETRY_BASE_MS * 2,
      kind: 'retry',
    });
    expect(planInboxStreamReconnect(new InboxStreamError(502), 1, highest)).toEqual({
      delay: INBOX_STREAM_RETRY_BASE_MS * 2,
      kind: 'retry',
    });
  });
});

describe('inbox stream loop', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('backs off after repeated failures and resets once the stream is ready', async () => {
    const outcomes: ((onReady: () => void) => Promise<void>)[] = [
      () => Promise.reject(new TypeError('network')),
      () => Promise.reject(new TypeError('network')),
      (onReady) => {
        onReady();
        return Promise.resolve();
      },
    ];
    const subscribe = vi.fn((onReady: () => void) =>
      (outcomes.shift() ?? (() => new Promise<void>(() => {})))(onReady),
    );
    const loop = createInboxStreamLoop(subscribe, highest);

    loop.start();
    await vi.advanceTimersByTimeAsync(0);
    expect(subscribe).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(INBOX_STREAM_RETRY_BASE_MS - 1);
    expect(subscribe).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(subscribe).toHaveBeenCalledTimes(2);

    // 第二次失败后等待翻倍。
    await vi.advanceTimersByTimeAsync(INBOX_STREAM_RETRY_BASE_MS * 2 - 1);
    expect(subscribe).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(subscribe).toHaveBeenCalledTimes(3);

    // 第三次连上并收到 ready 后断开：退避回到首次的等待时间。
    await vi.advanceTimersByTimeAsync(INBOX_STREAM_RETRY_BASE_MS);
    expect(subscribe).toHaveBeenCalledTimes(4);
    loop.stop();
  });

  it('stays stopped after the session is rejected until started again', async () => {
    const subscribe = vi
      .fn<(onReady: () => void, signal: AbortSignal) => Promise<void>>()
      .mockRejectedValueOnce(new InboxStreamError(401))
      .mockImplementation(() => new Promise<void>(() => {}));
    const loop = createInboxStreamLoop(subscribe, highest);

    loop.start();
    await vi.advanceTimersByTimeAsync(INBOX_STREAM_RETRY_MAX_MS * 10);
    expect(subscribe).toHaveBeenCalledTimes(1);
    expect(loop.isHalted()).toBe(true);
    expect(vi.getTimerCount()).toBe(0);

    loop.start();
    await vi.advanceTimersByTimeAsync(0);
    expect(subscribe).toHaveBeenCalledTimes(2);
    expect(loop.isHalted()).toBe(false);
    loop.stop();
  });

  it('does not reconnect after it is stopped', async () => {
    let signal: AbortSignal | undefined;
    const subscribe = vi.fn((_onReady: () => void, current: AbortSignal) => {
      signal = current;
      return new Promise<void>((_resolve, reject) => {
        current.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      });
    });
    const loop = createInboxStreamLoop(subscribe, highest);

    loop.start();
    loop.stop();
    await vi.advanceTimersByTimeAsync(INBOX_STREAM_REJECTED_RETRY_MS);
    expect(signal?.aborted).toBe(true);
    expect(subscribe).toHaveBeenCalledTimes(1);
    expect(vi.getTimerCount()).toBe(0);
  });
});
