/** 429 没有可读的 Retry-After 时的等待时间。 */
export const DEFAULT_RETRY_AFTER_MS = 5000;
/** 服务端按每分钟计数，等待不会超过一个窗口。 */
const MAX_RETRY_AFTER_MS = 60_000;
const HTTP_TOO_MANY_REQUESTS = 429;

interface ErrorWithResponse {
  response?: { headers?: unknown; status?: unknown };
}

/** 读取 Axios 响应头：AxiosHeaders 用 get（不区分大小写），普通对象的键已是小写。 */
function readHeader(headers: unknown, name: string): unknown {
  if (!headers || typeof headers !== 'object') return undefined;
  const getter = (headers as { get?: unknown }).get;
  if (typeof getter === 'function') return getter.call(headers, name);
  return (headers as Record<string, unknown>)[name];
}

/**
 * 请求被限流（HTTP 429）时返回建议的等待毫秒数，按响应头 Retry-After（秒）计算；其他错误返回 undefined。
 */
export function rateLimitRetryAfterMs(error: unknown): number | undefined {
  if (!error || typeof error !== 'object') return undefined;
  const response = (error as ErrorWithResponse).response;
  if (response?.status !== HTTP_TOO_MANY_REQUESTS) return undefined;
  const seconds = Number(readHeader(response.headers, 'retry-after'));
  if (!Number.isFinite(seconds) || seconds <= 0) return DEFAULT_RETRY_AFTER_MS;
  return Math.min(seconds * 1000, MAX_RETRY_AFTER_MS);
}
