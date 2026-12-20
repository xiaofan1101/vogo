import type { AttachmentApi } from '#/api/system/attachment';

import { rateLimitRetryAfterMs } from '#/utils/retry-after';

/**
 * 分片大小，与服务端一致（8 MB）：大于一片的文件走分片上传，第 0 片按它切出来计算哈希。
 * 服务端在开始上传时返回分片大小，切片以返回值为准。
 */
export const CHUNK_BYTES = 8 * 1024 * 1024;
/** 每个文件同时上传的分片数：中断时最多重传 3 × 8 MB。 */
export const CHUNK_CONCURRENCY = 3;
/** 网络或服务端出错时自动重试的次数（间隔 1、2、4 秒），用完后暂停，等用户点「继续」。 */
export const CHUNK_TRANSIENT_RETRIES = 3;
/** 被限流时按 Retry-After 等待后继续的最多次数。 */
export const CHUNK_RATE_LIMIT_RETRIES = 5;
/** 合并期间查询状态的间隔。 */
export const MERGE_POLL_INTERVAL_MS = 2000;

/**
 * hashing 计算第 0 片哈希；uploading 上传分片；merging 服务器合并中；done 已登记为附件；
 * paused 中断（网络、服务暂时不可用），可以继续；failed 失败（文件不合格等），不能继续。
 */
export type ChunkedUploadPhase =
  | 'cancelled'
  | 'done'
  | 'failed'
  | 'hashing'
  | 'merging'
  | 'paused'
  | 'uploading';

export interface ChunkedUploadSnapshot {
  phase: ChunkedUploadPhase;
  /** 服务器已收到的字节数 */
  uploadedBytes: number;
  totalBytes: number;
  /** 本次从断点继续时已有的百分比，从头开始为 0 */
  resumedPercent: number;
  /** 中断或失败的原因（服务器按界面语言给出的提示）；网络中断时为空 */
  error: string;
  attachmentId: string;
}

export interface ChunkedUploadApi {
  begin: (params: AttachmentApi.ChunkBeginParams) => Promise<AttachmentApi.ChunkState>;
  upload: (uploadId: string, index: number, chunk: Blob, signal: AbortSignal) => Promise<unknown>;
  merge: (uploadId: string) => Promise<AttachmentApi.ChunkState>;
  progress: (uploadId: string) => Promise<AttachmentApi.ChunkState>;
  cancel: (uploadId: string) => Promise<unknown>;
}

export interface ChunkedUploadOptions {
  api: ChunkedUploadApi;
  onChange: (snapshot: ChunkedUploadSnapshot) => void;
  /** 计算 SHA-256（小写十六进制），测试可替换。 */
  digest?: (data: ArrayBuffer) => Promise<string>;
  /** 等待给定毫秒数，测试可替换。 */
  wait?: (ms: number) => Promise<void>;
  concurrency?: number;
}

export interface ChunkedUpload {
  /** 开始或继续上传，直到登记为附件（返回附件 ID），或中断、失败、取消（返回 undefined，原因见快照）。 */
  start: () => Promise<string | undefined>;
  /** 停止上传并删除服务器上已传的分片。 */
  cancel: () => Promise<void>;
  /** 停止上传但保留服务器上的分片（离开页面时），之后可以继续。 */
  pause: () => Promise<void>;
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

export async function sha256Hex(data: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', data);
  return [...new Uint8Array(digest)].map((value) => value.toString(16).padStart(2, '0')).join('');
}

/** 大于一片的文件走分片上传，其余仍一次上传。 */
export function needsChunkedUpload(file: { size: number }) {
  return file.size > CHUNK_BYTES;
}

interface HttpError {
  code?: string;
  name?: string;
  response?: { data?: { message?: unknown }; status?: number };
}

function httpStatus(error: unknown) {
  return (error as HttpError | undefined)?.response?.status;
}

function isAborted(error: unknown) {
  const value = error as HttpError | undefined;
  return value?.name === 'CanceledError' || value?.code === 'ERR_CANCELED';
}

/** 没有响应（断网、超时）或服务端 5xx：稍后重试可能成功。 */
function isTransient(error: unknown) {
  const status = httpStatus(error);
  return status === undefined || status >= 500;
}

function errorText(error: unknown) {
  const message = (error as HttpError | undefined)?.response?.data?.message;
  return typeof message === 'string' ? message : '';
}

class UploadStopped extends Error {}

/**
 * 一个文件的分片上传：开始（或找回原来的续传记录）→ 先传第 0 片、再并发传缺的分片 → 请求合并并轮询到结束。
 * 同一波失败（并发的几个请求同时断网）只算一次重试；重试用完进入 paused，start() 可以从服务器记下的断点继续。
 */
export function createChunkedUpload(file: File, options: ChunkedUploadOptions): ChunkedUpload {
  const { api, onChange } = options;
  const digest = options.digest ?? sha256Hex;
  const wait = options.wait ?? sleep;
  const concurrency = options.concurrency ?? CHUNK_CONCURRENCY;
  const snapshot: ChunkedUploadSnapshot = {
    attachmentId: '',
    error: '',
    phase: 'hashing',
    resumedPercent: 0,
    totalBytes: file.size,
    uploadedBytes: 0,
  };
  let uploadId = '';
  let controller = new AbortController();
  // 用户取消或离开页面时停止：cancel 还要删除服务器上的分片，pause 保留。
  let stopping: 'cancel' | 'pause' | undefined;
  // 暂停、取消在别的回调里改 stopping，循环条件每次都要读当前值。
  const isStopping = () => stopping !== undefined;
  let running: Promise<string | undefined> | undefined;

  function update(patch: Partial<ChunkedUploadSnapshot>) {
    Object.assign(snapshot, patch);
    onChange({ ...snapshot });
  }

  // 重试的等待在并发的请求之间共享：一波失败只等一次、只算一次。
  let gate: Promise<void> | undefined;
  let wave = 0;
  let transientFailures = 0;
  let rateLimits = 0;

  function holdFor(ms: number) {
    gate ??= wait(ms).then(() => {
      gate = undefined;
    });
  }

  async function withRetry<T>(request: () => Promise<T>): Promise<T> {
    for (;;) {
      if (gate) await gate;
      if (stopping) throw new UploadStopped();
      const startedIn = wave;
      try {
        const result = await request();
        transientFailures = 0;
        return result;
      } catch (error) {
        if (stopping || isAborted(error)) throw new UploadStopped();
        // 等待期间发出的请求与已经安排的等待属于同一波失败，直接等完再试。
        if (startedIn !== wave) continue;
        const retryAfter = rateLimitRetryAfterMs(error);
        if (retryAfter !== undefined && rateLimits < CHUNK_RATE_LIMIT_RETRIES) {
          rateLimits++;
          wave++;
          holdFor(retryAfter);
          continue;
        }
        if (
          retryAfter === undefined &&
          isTransient(error) &&
          transientFailures < CHUNK_TRANSIENT_RETRIES
        ) {
          wave++;
          holdFor(1000 * 2 ** transientFailures);
          transientFailures++;
          continue;
        }
        throw error;
      }
    }
  }

  function chunkBlob(index: number, chunkSize: number) {
    const start = index * chunkSize;
    return file.slice(start, Math.min(start + chunkSize, file.size));
  }

  async function uploadChunk(index: number, chunkSize: number) {
    const blob = chunkBlob(index, chunkSize);
    await withRetry(() => api.upload(uploadId, index, blob, controller.signal));
    update({ uploadedBytes: snapshot.uploadedBytes + blob.size });
  }

  /** 先传第 0 片（服务器按它识别文件类型、开始对象存储的分片上传），再并发传其余缺的分片；任一片最终失败时停下。 */
  async function uploadMissing(state: AttachmentApi.ChunkState) {
    const received = new Set(state.receivedChunks);
    const missing = Array.from({ length: state.chunkCount }, (_, index) => index).filter(
      (index) => !received.has(index),
    );
    if (missing[0] === 0) {
      await uploadChunk(0, state.chunkSize);
      missing.shift();
    }
    let failure: unknown;
    const worker = async () => {
      while (missing.length > 0 && failure === undefined && !isStopping()) {
        const index = missing.shift() as number;
        try {
          await uploadChunk(index, state.chunkSize);
        } catch (error) {
          failure ??= error;
          controller.abort();
        }
      }
    };
    await Promise.all(Array.from({ length: Math.min(concurrency, missing.length) }, worker));
    if (failure !== undefined) throw failure;
  }

  async function waitForMerge(initial: AttachmentApi.ChunkState) {
    let state = initial;
    for (;;) {
      if (state.status === 'done') {
        update({ attachmentId: state.attachmentId, phase: 'done', uploadedBytes: file.size });
        return state.attachmentId;
      }
      if (state.status === 'failed') {
        update({ error: state.error, phase: 'failed' });
        return undefined;
      }
      // 合并暂时失败（存储、扫描服务不可用）：服务器保留了分片，继续时重新合并。
      if (state.status === 'uploading') {
        update({ error: state.error, phase: 'paused' });
        return undefined;
      }
      update({ phase: 'merging' });
      await wait(MERGE_POLL_INTERVAL_MS);
      if (stopping) throw new UploadStopped();
      state = await withRetry(() => api.progress(uploadId));
    }
  }

  async function run(): Promise<string | undefined> {
    stopping = undefined;
    controller = new AbortController();
    transientFailures = 0;
    rateLimits = 0;
    update({ error: '', phase: 'hashing' });
    try {
      const headSha256 = await digest(await file.slice(0, CHUNK_BYTES).arrayBuffer());
      let state = await withRetry(() =>
        api.begin({
          headSha256,
          lastModified: file.lastModified,
          name: file.name,
          size: file.size,
        }),
      );
      uploadId = state.uploadId;
      const receivedBytes = state.receivedChunks.reduce(
        (total, index) => total + chunkBlob(index, state.chunkSize).size,
        0,
      );
      update({
        phase: 'uploading',
        resumedPercent: Math.floor((receivedBytes * 100) / file.size),
        uploadedBytes: receivedBytes,
      });
      if (state.status === 'uploading') {
        await uploadMissing(state);
        if (stopping) throw new UploadStopped();
        update({ phase: 'merging' });
        state = await withRetry(() => api.merge(uploadId));
      }
      return await waitForMerge(state);
    } catch (error) {
      if (stopping || error instanceof UploadStopped) {
        update({ phase: stopping === 'cancel' ? 'cancelled' : 'paused' });
        return undefined;
      }
      const resumable = isTransient(error) || rateLimitRetryAfterMs(error) !== undefined;
      update({ error: errorText(error), phase: resumable ? 'paused' : 'failed' });
      return undefined;
    }
  }

  async function stop(reason: 'cancel' | 'pause') {
    stopping = reason;
    controller.abort();
    await running;
  }

  return {
    async cancel() {
      await stop('cancel');
      update({ phase: 'cancelled' });
      if (uploadId) await api.cancel(uploadId);
    },
    async pause() {
      if (!running) return;
      await stop('pause');
    },
    start() {
      running = run().finally(() => {
        running = undefined;
      });
      return running;
    },
  };
}
