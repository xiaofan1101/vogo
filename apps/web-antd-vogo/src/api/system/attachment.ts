import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace AttachmentApi {
  export interface Item {
    id: string;
    name: string;
    size: number;
    ext: string;
    mimeType: string;
    driver: string;
    createdAt: string;
    /** 上传人 */
    createdByName: string;
    /** 图片的短期预览链接，其他类型为空 */
    thumbnailUrl: string;
    /** 文件所在的存储配置，只对平台返回 */
    storageConfigName?: string;
  }
  /** 当前租户附件用量与上传限制；quotaMb 为 0 表示不限，allowedExt 为空表示不限后缀。 */
  export interface Usage {
    fileCount: number;
    quotaMb: number;
    totalSize: number;
    maxSizeMb: number;
    allowedExt: string[];
  }
  /** 引用附件的一类业务记录，recordIds 最多列出前 20 条。 */
  export interface Reference {
    table: string;
    column: string;
    count: number;
    recordIds: string[];
  }
  /**
   * 大文件分片上传的续传记录状态：uploading 上传中（receivedChunks 是已收到的分片序号），merging 合并中，
   * done 已登记为附件（attachmentId），failed 失败且不能重试；error 是最近一次合并失败的原因，上传中且有 error 时可以重试合并。
   */
  export interface ChunkState {
    uploadId: string;
    chunkSize: number;
    chunkCount: number;
    receivedChunks: number[];
    status: 'done' | 'failed' | 'merging' | 'uploading';
    attachmentId: string;
    error: string;
  }
  /** 开始或继续分片上传的文件信息；headSha256 是第 0 片的 SHA-256（小写十六进制）。 */
  export interface ChunkBeginParams {
    name: string;
    size: number;
    lastModified: number;
    headSha256: string;
  }
  /** inline 预览图片和 PDF；attachment 下载并保留原文件名。 */
  export type Disposition = 'attachment' | 'inline';
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    name?: string;
    ext?: string;
    driver?: string;
    /** 上传人用户名或姓名 */
    uploader?: string;
    createdFrom?: string;
    createdTo?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }
}

/** 获取文件列表 */
export async function getAttachmentListApi(
  params: AttachmentApi.ListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: AttachmentApi.Item[]; total: number; totalCapped?: boolean }>(
    '/admin/attachment/list',
    { params, ...options },
  );
}

/** 获取当前租户附件用量与套餐存储配额 */
export async function getAttachmentUsageApi() {
  return requestClient.get<AttachmentApi.Usage>('/admin/attachment/usage');
}

/** 删除文件 */
export async function deleteAttachmentApi(ids: string[]) {
  return requestClient.post('/admin/attachment/delete', { ids });
}

/** 获取临时访问地址 */
export async function signAttachmentUrlApi(
  id: string,
  disposition: AttachmentApi.Disposition = 'attachment',
) {
  return requestClient.get<{ expiresAt: number; url: string }>('/admin/attachment/sign-url', {
    params: { disposition, id },
  });
}

/** 重命名文件；只改名称，后缀不变 */
export async function renameAttachmentApi(id: string, name: string) {
  return requestClient.post('/admin/attachment/rename', { id, name });
}

/** 把选中的文件打包成 zip 下载 */
export async function downloadAttachmentsApi(ids: string[]) {
  return requestClient.download('/admin/attachment/download', {
    params: { ids },
    paramsSerializer: 'brackets',
  });
}

/** 查看文件被哪些业务记录引用 */
export async function getAttachmentReferencesApi(id: string) {
  return requestClient.get<{ items: AttachmentApi.Reference[] }>('/admin/attachment/references', {
    params: { id },
  });
}

/** 上传文件 */
export async function uploadAttachmentApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<{ id: string }>('/admin/attachment/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

/** 开始或继续大文件分片上传；同一文件还在上传或合并时返回原来的记录和已收到的分片。 */
export async function beginChunkUploadApi(params: AttachmentApi.ChunkBeginParams) {
  return requestClient.post<AttachmentApi.ChunkState>('/admin/attachment/chunk/begin', params);
}

/** 上传一片；index 从 0 开始。 */
export async function uploadChunkApi(
  uploadId: string,
  index: number,
  chunk: Blob,
  signal?: AbortSignal,
) {
  const formData = new FormData();
  formData.append('uploadId', uploadId);
  formData.append('index', String(index));
  formData.append('file', chunk, `${index}.part`);
  return requestClient.post('/admin/attachment/chunk/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    signal,
  });
}

/** 分片收齐后开始合并，随后用 getChunkUploadProgressApi 轮询。 */
export async function mergeChunkUploadApi(uploadId: string) {
  return requestClient.post<AttachmentApi.ChunkState>('/admin/attachment/chunk/merge', {
    uploadId,
  });
}

/** 查询分片上传的状态 */
export async function getChunkUploadProgressApi(uploadId: string) {
  return requestClient.get<AttachmentApi.ChunkState>('/admin/attachment/chunk/progress', {
    params: { uploadId },
  });
}

/** 取消分片上传，删除已上传的分片；合并中不能取消。 */
export async function cancelChunkUploadApi(uploadId: string) {
  return requestClient.post('/admin/attachment/chunk/cancel', { uploadId });
}
