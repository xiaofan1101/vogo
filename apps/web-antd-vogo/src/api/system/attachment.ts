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
  /** inline 预览图片和 PDF；attachment 下载并保留原文件名。 */
  export type Disposition = 'attachment' | 'inline';
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    ext?: string;
    driver?: string;
    /** 上传人用户名或姓名 */
    uploader?: string;
    createdFrom?: string;
    createdTo?: string;
  }
}

/** 获取文件列表 */
export async function getAttachmentListApi(params: AttachmentApi.ListParams) {
  return requestClient.get<{ items: AttachmentApi.Item[]; total: number }>(
    '/admin/attachment/list',
    {
      params,
    },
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
  return requestClient.download<Blob>('/admin/attachment/download', {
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
