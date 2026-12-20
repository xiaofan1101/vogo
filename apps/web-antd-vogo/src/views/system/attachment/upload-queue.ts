import { rateLimitRetryAfterMs } from '#/utils/retry-after';

/** 同时上传的文件数：一次选中数百个文件时不一次性全部发出。 */
export const UPLOAD_CONCURRENCY = 4;
/** 单个文件因限流（429）重试的最多次数；服务端每分钟计数，按 Retry-After 等待后通常一次就能继续。 */
export const UPLOAD_RATE_LIMIT_RETRIES = 5;

export interface UploadQueueOptions<T> {
  concurrency?: number;
  maxRetries?: number;
  upload: (item: T) => Promise<unknown>;
  /** 等待给定毫秒数，测试可替换。 */
  wait?: (ms: number) => Promise<void>;
}

interface UploadTask<T> {
  attempts: number;
  item: T;
  reject: (error: unknown) => void;
  resolve: () => void;
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * 上传队列：最多 concurrency 个文件同时上传。某个文件遇到 429 时整个队列按 Retry-After 暂停，
 * 再从这个文件继续；其他错误或重试次数用完时，这个文件以最后一次的错误结束，不影响其余文件。
 */
export interface UploadQueue<T> {
  /** 加入队列，文件上传成功时完成，最终失败时以错误结束。 */
  add: (item: T) => Promise<void>;
}

export function createUploadQueue<T>(options: UploadQueueOptions<T>): UploadQueue<T> {
  const concurrency = options.concurrency ?? UPLOAD_CONCURRENCY;
  const maxRetries = options.maxRetries ?? UPLOAD_RATE_LIMIT_RETRIES;
  const wait = options.wait ?? sleep;
  const pending: UploadTask<T>[] = [];
  let active = 0;
  let paused: Promise<void> | undefined;
  // 限流退避在别的回调里设置和清除 paused，循环条件每次都要读当前值。
  const isPaused = () => paused !== undefined;

  function pauseFor(ms: number) {
    if (paused) return;
    paused = wait(ms).then(() => {
      paused = undefined;
      pump();
    });
  }

  async function run(task: UploadTask<T>) {
    active++;
    try {
      await options.upload(task.item);
      task.resolve();
    } catch (error) {
      const retryAfter = rateLimitRetryAfterMs(error);
      if (retryAfter !== undefined && task.attempts < maxRetries) {
        task.attempts++;
        pending.unshift(task);
        pauseFor(retryAfter);
      } else {
        task.reject(error);
      }
    } finally {
      active--;
      pump();
    }
  }

  function pump() {
    while (!isPaused() && active < concurrency) {
      const task = pending.shift();
      if (!task) return;
      void run(task);
    }
  }

  return {
    add(item: T) {
      return new Promise<void>((resolve, reject) => {
        pending.push({ attempts: 0, item, reject, resolve });
        pump();
      });
    },
  };
}
