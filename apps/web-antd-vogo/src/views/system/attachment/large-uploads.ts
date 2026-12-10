import type { ChunkedUpload, ChunkedUploadApi, ChunkedUploadPhase } from './chunked-upload';

import { reactive } from 'vue';

import { createChunkedUpload } from './chunked-upload';

/** 列表里的一个大文件；queued 表示在排队，前面的大文件传完才开始。 */
export interface LargeUploadItem {
  key: string;
  name: string;
  size: number;
  phase: 'queued' | ChunkedUploadPhase;
  uploadedBytes: number;
  resumedPercent: number;
  error: string;
}

export interface LargeUploadsOptions {
  api: ChunkedUploadApi;
  /** 文件登记为附件后调用。 */
  onDone: (item: LargeUploadItem, attachmentId: string) => void;
  createUpload?: typeof createChunkedUpload;
}

/** 列表里还没结束、需要占用上传通道或等待用户处理的阶段。 */
const ACTIVE_PHASES = new Set<LargeUploadItem['phase']>(['hashing', 'merging', 'uploading']);

/**
 * 大文件上传列表：一次只传一个大文件（每个文件内部并发传 3 片），其余排队；中断的文件点「继续」后重新排队。
 */
export function useLargeUploads(options: LargeUploadsOptions) {
  const create = options.createUpload ?? createChunkedUpload;
  const items = reactive<LargeUploadItem[]>([]);
  const uploads = new Map<string, ChunkedUpload>();
  let sequence = 0;
  let running = false;
  let stopped = false;

  function find(key: string) {
    return items.find((item) => item.key === key);
  }

  async function pump() {
    if (running || stopped) return;
    const next = items.find((item) => item.phase === 'queued');
    const upload = next && uploads.get(next.key);
    if (!next || !upload) return;
    running = true;
    try {
      const attachmentId = await upload.start();
      if (attachmentId) options.onDone(next, attachmentId);
    } finally {
      running = false;
      void pump();
    }
  }

  function add(file: File) {
    const key = `${++sequence}:${file.name}`;
    const item = reactive<LargeUploadItem>({
      error: '',
      key,
      name: file.name,
      phase: 'queued',
      resumedPercent: 0,
      size: file.size,
      uploadedBytes: 0,
    });
    uploads.set(
      key,
      create(file, {
        api: options.api,
        onChange(snapshot) {
          Object.assign(item, {
            error: snapshot.error,
            phase: snapshot.phase,
            resumedPercent: snapshot.resumedPercent,
            uploadedBytes: snapshot.uploadedBytes,
          });
        },
      }),
    );
    items.push(item);
    void pump();
    return item;
  }

  /** 中断的文件重新排队，从服务器记下的断点继续。 */
  function resume(key: string) {
    const item = find(key);
    if (item?.phase !== 'paused') return;
    item.phase = 'queued';
    void pump();
  }

  /** 取消上传并删除服务器上已传的分片；排队中的文件直接移出队列。合并中不能取消。 */
  async function cancel(key: string) {
    const item = find(key);
    const upload = uploads.get(key);
    if (!item || !upload || item.phase === 'merging') return;
    if (item.phase === 'queued') item.phase = 'cancelled';
    await upload.cancel();
  }

  function remove(key: string) {
    const index = items.findIndex((entry) => entry.key === key);
    const item = items[index];
    if (!item || ACTIVE_PHASES.has(item.phase)) return;
    items.splice(index, 1);
    uploads.delete(key);
  }

  /** 离开页面时停止上传，服务器上的分片保留，回来后重新选择同一个文件即可继续。 */
  async function stopAll() {
    stopped = true;
    await Promise.all([...uploads.values()].map((upload) => upload.pause()));
  }

  return { add, cancel, items, remove, resume, stopAll };
}
