import type {
  ChunkedUpload,
  ChunkedUploadApi,
  ChunkedUploadSnapshot,
} from '../system/attachment/chunked-upload';

import type { AttachmentApi } from '#/api/system/attachment';

import { describe, expect, it, vi } from 'vitest';

import {
  CHUNK_BYTES,
  createChunkedUpload,
  MERGE_POLL_INTERVAL_MS,
  needsChunkedUpload,
} from '../system/attachment/chunked-upload';
import { useLargeUploads } from '../system/attachment/large-uploads';

const FILE_SIZE = 2 * CHUNK_BYTES + 5;

function bigFile() {
  return new File([new Uint8Array(FILE_SIZE)], 'video.mp4', { lastModified: 1_765_000_000_000 });
}

function httpError(status: number, message = '') {
  return Object.assign(new Error(`HTTP ${status}`), {
    response: { data: { message }, headers: {}, status },
  });
}

const networkError = () => new Error('Network Error');

interface FakeServerOptions {
  received?: number[];
  /** 第 attempt 次（从 1 开始）上传第 index 片时返回的错误。 */
  failUpload?: (index: number, attempt: number) => Error | undefined;
  /** 合并后依次返回的状态，用完后返回已完成。 */
  progress?: Partial<AttachmentApi.ChunkState>[];
  merged?: Partial<AttachmentApi.ChunkState>;
}

function fakeServer(options: FakeServerOptions = {}) {
  const received = new Set(options.received ?? []);
  const uploads: number[] = [];
  const attempts = new Map<number, number>();
  const progress = [...(options.progress ?? [])];
  const state = (patch: Partial<AttachmentApi.ChunkState> = {}): AttachmentApi.ChunkState => ({
    attachmentId: '',
    chunkCount: 3,
    chunkSize: CHUNK_BYTES,
    error: '',
    receivedChunks: [...received].sort(),
    status: 'uploading',
    uploadId: 'upload-1',
    ...patch,
  });
  const api: ChunkedUploadApi = {
    begin: vi.fn(async () => state()),
    cancel: vi.fn(async () => undefined),
    merge: vi.fn(async () => state({ status: 'merging', ...options.merged })),
    progress: vi.fn(async () =>
      state(progress.shift() ?? { attachmentId: 'attachment-1', status: 'done' }),
    ),
    upload: vi.fn(async (_uploadId: string, index: number, chunk: Blob) => {
      const attempt = (attempts.get(index) ?? 0) + 1;
      attempts.set(index, attempt);
      const failure = options.failUpload?.(index, attempt);
      if (failure) throw failure;
      expect(chunk.size).toBe(index === 2 ? 5 : CHUNK_BYTES);
      uploads.push(index);
      received.add(index);
    }),
  };
  return { api, received, uploads };
}

function startUpload(api: ChunkedUploadApi) {
  const snapshots: ChunkedUploadSnapshot[] = [];
  const waits: number[] = [];
  const upload = createChunkedUpload(bigFile(), {
    api,
    digest: async () => 'a'.repeat(64),
    onChange: (snapshot) => snapshots.push(snapshot),
    wait: async (ms) => {
      waits.push(ms);
    },
  });
  return { last: () => snapshots.at(-1)!, snapshots, upload, waits };
}

describe('chunked attachment upload', () => {
  it('uses chunks only for files larger than one chunk', () => {
    expect(needsChunkedUpload({ size: CHUNK_BYTES })).toBe(false);
    expect(needsChunkedUpload({ size: CHUNK_BYTES + 1 })).toBe(true);
  });

  it('uploads the first chunk before the others, then merges and polls until the attachment is registered', async () => {
    const server = fakeServer({ progress: [{ status: 'merging' }] });
    const { last, upload, waits } = startUpload(server.api);

    await expect(upload.start()).resolves.toBe('attachment-1');

    expect(server.uploads[0]).toBe(0);
    expect([...server.uploads].sort()).toEqual([0, 1, 2]);
    expect(server.api.merge).toHaveBeenCalledWith('upload-1');
    expect(waits).toEqual([MERGE_POLL_INTERVAL_MS, MERGE_POLL_INTERVAL_MS]);
    expect(last()).toMatchObject({
      attachmentId: 'attachment-1',
      phase: 'done',
      uploadedBytes: FILE_SIZE,
    });
  });

  it('resumes from the chunks the server already has', async () => {
    const server = fakeServer({ received: [0, 2] });
    const { snapshots, upload } = startUpload(server.api);

    await upload.start();

    expect(server.uploads).toEqual([1]);
    const resumed = snapshots.find((snapshot) => snapshot.phase === 'uploading');
    expect(resumed?.resumedPercent).toBe(Math.floor(((CHUNK_BYTES + 5) * 100) / FILE_SIZE));
  });

  it('retries a chunk after a network error and pauses after repeated failures', async () => {
    const flaky = fakeServer({
      failUpload: (index, attempt) => (index === 1 && attempt === 1 ? networkError() : undefined),
    });
    const retried = startUpload(flaky.api);
    await expect(retried.upload.start()).resolves.toBe('attachment-1');
    expect(retried.waits[0]).toBe(1000);

    const offline = fakeServer({
      failUpload: (index) => (index === 1 ? networkError() : undefined),
    });
    const paused = startUpload(offline.api);
    await expect(paused.upload.start()).resolves.toBeUndefined();
    expect(paused.last()).toMatchObject({ error: '', phase: 'paused' });
    // 别的分片成功时重新计数；只剩这一片反复失败时按 1、2、4 秒重试后暂停。
    expect(paused.waits.slice(-3)).toEqual([1000, 2000, 4000]);
  });

  it('stops with the server message when a chunk is rejected', async () => {
    const server = fakeServer({
      failUpload: (index) => (index === 1 ? httpError(400, '上传文件大小不一致') : undefined),
    });
    const { last, upload } = startUpload(server.api);

    await upload.start();

    expect(last()).toMatchObject({ error: '上传文件大小不一致', phase: 'failed' });
    expect(server.api.merge).not.toHaveBeenCalled();
  });

  it('pauses when the merge fails temporarily and merges again on resume', async () => {
    const server = fakeServer({
      progress: [{ error: '文件安全扫描暂不可用，请稍后重试', status: 'uploading' }],
    });
    const { last, upload } = startUpload(server.api);

    await expect(upload.start()).resolves.toBeUndefined();
    expect(last()).toMatchObject({ error: '文件安全扫描暂不可用，请稍后重试', phase: 'paused' });

    await expect(upload.start()).resolves.toBe('attachment-1');
    expect(server.uploads).toHaveLength(3);
    expect(server.api.merge).toHaveBeenCalledTimes(2);
  });

  it('reports a failed merge without retrying', async () => {
    const server = fakeServer({
      progress: [{ error: '文件包含病毒或恶意内容，已拒绝上传', status: 'failed' }],
    });
    const { last, upload } = startUpload(server.api);

    await upload.start();

    expect(last()).toMatchObject({ error: '文件包含病毒或恶意内容，已拒绝上传', phase: 'failed' });
  });

  it('cancels the upload and deletes the chunks on the server', async () => {
    let release: () => void = () => undefined;
    const server = fakeServer();
    server.api.upload = vi.fn(
      (_uploadId: string, _index: number, _chunk: Blob, signal: AbortSignal) =>
        new Promise((_resolve, reject) => {
          release = () => reject(Object.assign(new Error('canceled'), { code: 'ERR_CANCELED' }));
          signal.addEventListener('abort', () => release());
        }),
    );
    const { last, upload } = startUpload(server.api);

    const running = upload.start();
    await vi.waitFor(() => expect(server.api.upload).toHaveBeenCalled());
    await upload.cancel();

    await expect(running).resolves.toBeUndefined();
    expect(server.api.cancel).toHaveBeenCalledWith('upload-1');
    expect(last().phase).toBe('cancelled');
  });
});

describe('large upload list', () => {
  function controllableUpload() {
    let finish: (id: string | undefined) => void = () => undefined;
    const start = vi.fn(
      () =>
        new Promise<string | undefined>((resolve) => {
          finish = resolve;
        }),
    );
    const upload: ChunkedUpload = {
      cancel: vi.fn(async () => undefined),
      pause: vi.fn(async () => undefined),
      start,
    };
    return { finish: (id: string | undefined) => finish(id), start, upload };
  }

  it('uploads one large file at a time and requeues interrupted files on resume', async () => {
    const first = controllableUpload();
    const second = controllableUpload();
    const queue = [first.upload, second.upload];
    const done: string[] = [];
    const uploads = useLargeUploads({
      api: fakeServer().api,
      createUpload: (_file, options) => {
        const next = queue.shift()!;
        return {
          ...next,
          start: () => {
            options.onChange({
              attachmentId: '',
              error: '',
              phase: 'uploading',
              resumedPercent: 0,
              totalBytes: 1,
              uploadedBytes: 0,
            });
            return next.start();
          },
        };
      },
      onDone: (item, attachmentId) => done.push(`${item.name}:${attachmentId}`),
    });

    uploads.add(new File(['a'], 'a.mp4'));
    uploads.add(new File(['b'], 'b.mp4'));
    expect(first.start).toHaveBeenCalledTimes(1);
    expect(second.start).not.toHaveBeenCalled();
    expect(uploads.items.map((item) => item.phase)).toEqual(['uploading', 'queued']);

    first.finish('attachment-a');
    await vi.waitFor(() => expect(second.start).toHaveBeenCalledTimes(1));
    expect(done).toEqual(['a.mp4:attachment-a']);

    uploads.items[1]!.phase = 'paused';
    second.finish(undefined);
    uploads.resume(uploads.items[1]!.key);
    await vi.waitFor(() => expect(second.start).toHaveBeenCalledTimes(2));

    await uploads.stopAll();
    expect(second.upload.pause).toHaveBeenCalled();
  });
});
