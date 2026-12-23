import type { AuditInfo } from '#/api/core/audit';
import type { LargeListQuery } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace GalleryApi {
  /** tenant 本租户图片，platform 平台内置图片 */
  export type Source = 'platform' | 'tenant';

  export interface Item extends AuditInfo {
    id: string;
    name: string;
    /** 1 启用，2 停用 */
    status: number;
    sort: number;
    source: Source;
    /** false 表示平台内置图片，当前租户只能查看 */
    editable: boolean;
    /** 临时访问地址 */
    url: string;
    /** url 的失效时间（秒级时间戳） */
    expiresAt: number;
  }

  export interface ListParams extends LargeListQuery {
    name?: string;
    page?: number;
    pageSize?: number;
    source?: Source;
    /** 不传表示全部 */
    status?: number;
  }

  export interface CreateParams {
    file: File;
    name: string;
    sort?: number;
    status: number;
  }

  export interface UpdateParams {
    id: string;
    name: string;
    sort?: number;
    status: number;
  }
}

/** 获取图库图片列表 */
export async function getGalleryListApi(
  params: GalleryApi.ListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: GalleryApi.Item[]; total: number; totalCapped?: boolean }>(
    '/admin/gallery/list',
    { params, ...options },
  );
}

/** 上传图库图片：jpg、png、webp、gif，不超过 50 MB */
export async function createGalleryImageApi(data: GalleryApi.CreateParams) {
  const formData = new FormData();
  formData.append('file', data.file);
  formData.append('name', data.name);
  if (data.sort !== undefined) formData.append('sort', String(data.sort));
  formData.append('status', String(data.status));
  return requestClient.post<{ id: string }>('/admin/gallery/create', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

/** 修改本租户图片的名称、排序和状态 */
export async function updateGalleryImageApi(data: GalleryApi.UpdateParams) {
  return requestClient.post('/admin/gallery/update', data);
}

/** 从图库移除本租户的图片，图片文件仍保留在文件管理中 */
export async function deleteGalleryImagesApi(ids: string[]) {
  return requestClient.post('/admin/gallery/delete', { ids });
}
