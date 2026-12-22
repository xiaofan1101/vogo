/** 首次重连的等待上限；之后每次失败翻倍。 */
export const INBOX_STREAM_RETRY_BASE_MS = 3000;
/** 普通失败（网络中断、服务重启、5xx）重连等待的上限。 */
export const INBOX_STREAM_RETRY_MAX_MS = 60_000;
/** 服务端拒绝连接（如推送连接过多）后的等待上限：不再频繁重连，留给其他页面关闭后自动恢复。 */
export const INBOX_STREAM_REJECTED_RETRY_MS = 5 * 60_000;

/** 推送连接建立失败时携带 HTTP 状态码，供重连策略区分会话失效、服务端拒绝和临时故障。 */
export class InboxStreamError extends Error {
  readonly status: number;

  constructor(status: number) {
    super(`Inbox stream failed with status ${status}`);
    this.name = 'InboxStreamError';
    this.status = status;
  }
}

export type InboxStreamReconnect = { delay: number; kind: 'retry' } | { kind: 'stop' };

/** 等量抖动：一半固定、一半随机，避免大量页面在同一时刻重连。 */
function jitter(ceiling: number, random: () => number): number {
  return Math.round(ceiling / 2 + random() * (ceiling / 2));
}

/** 第 attempt 次（从 0 开始）普通失败后的等待时间：指数增长，不超过 INBOX_STREAM_RETRY_MAX_MS。 */
export function inboxStreamRetryDelay(attempt: number, random: () => number = Math.random): number {
  const exponential = INBOX_STREAM_RETRY_BASE_MS * 2 ** attempt;
  return jitter(Math.min(INBOX_STREAM_RETRY_MAX_MS, exponential), random);
}

/**
 * 决定推送连接结束后是否、多久后重连：
 * - 401/403 会话失效或无权限：停止重连，交给请求拦截器的登录失效流程，重新登录后再启动；
 * - 其他 4xx（推送连接过多等服务端拒绝）：长时间后再试；
 * - 网络错误、5xx、连接正常结束：指数退避加抖动。
 */
export function planInboxStreamReconnect(
  error: unknown,
  attempt: number,
  random: () => number = Math.random,
): InboxStreamReconnect {
  if (error instanceof DOMException && error.name === 'AbortError') return { kind: 'stop' };
  if (error instanceof InboxStreamError) {
    if (error.status === 401 || error.status === 403) return { kind: 'stop' };
    if (error.status >= 400 && error.status < 500) {
      return { delay: jitter(INBOX_STREAM_REJECTED_RETRY_MS, random), kind: 'retry' };
    }
  }
  return { delay: inboxStreamRetryDelay(attempt, random), kind: 'retry' };
}

export interface InboxStreamLoop {
  /** 会话失效后已停止重连，需要在拿到新的登录令牌后重新 start。 */
  isHalted: () => boolean;
  start: () => void;
  stop: () => void;
}

/**
 * 维持收件箱推送连接：连接结束后按 planInboxStreamReconnect 重连，收到 ready 事件后重置退避。
 * subscribe 在连接建立并收到 ready 时调用 onReady，连接结束时 resolve，失败时 reject。
 */
export function createInboxStreamLoop(
  subscribe: (onReady: () => void, signal: AbortSignal) => Promise<void>,
  random: () => number = Math.random,
): InboxStreamLoop {
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let attempt = 0;
  let halted = false;

  function stop() {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
    controller?.abort();
    controller = undefined;
  }

  function scheduleReconnect(current: AbortController, error: unknown) {
    if (current.signal.aborted || controller !== current) return;
    const plan = planInboxStreamReconnect(error, attempt, random);
    controller = undefined;
    if (plan.kind === 'stop') {
      halted = true;
      return;
    }
    attempt += 1;
    timer = setTimeout(start, plan.delay);
  }

  function start() {
    stop();
    halted = false;
    const current = new AbortController();
    controller = current;
    const resetBackoff = () => {
      attempt = 0;
    };
    void subscribe(resetBackoff, current.signal).then(
      () => scheduleReconnect(current, undefined),
      (error: unknown) => scheduleReconnect(current, error),
    );
  }

  return { isHalted: () => halted, start, stop };
}
