import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace CmsDocumentApi {
  export interface CategoryItem extends AuditInfo {
    id: string;
    pid: string;
    name: string;
    slug: string;
    status: number;
    sort: number;
    remark: string;
  }

  export interface DocumentItem extends AuditInfo {
    id: string;
    categoryId: string;
    categoryName: string;
    title: string;
    slug: string;
    summary: string;
    content: string;
    status: number;
    sort: number;
    seoTitle: string;
    seoKeywords: string;
    seoDescription: string;
    publishedAt: string;
  }
}

export function getCmsDocumentCategoryListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CmsDocumentApi.CategoryItem[]; total: number }>(
    '/admin/cms/doc/category/list',
    { params },
  );
}

export function saveCmsDocumentCategoryApi(data: Partial<CmsDocumentApi.CategoryItem>) {
  return requestClient.post('/admin/cms/doc/category/save', data);
}

export function deleteCmsDocumentCategoryApi(ids: string[]) {
  return requestClient.post('/admin/cms/doc/category/delete', { ids });
}

export function setCmsDocumentCategoryStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/doc/category/status', { ids, status });
}

export function getCmsDocumentListApi(params: Record<string, any>, options?: ListRequestOptions) {
  return requestClient.get<{
    items: CmsDocumentApi.DocumentItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/cms/doc/list', { params, ...options });
}

export function saveCmsDocumentApi(data: Partial<CmsDocumentApi.DocumentItem>) {
  return requestClient.post('/admin/cms/doc/save', data);
}

export function deleteCmsDocumentApi(ids: string[]) {
  return requestClient.post('/admin/cms/doc/delete', { ids });
}

export function setCmsDocumentStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/doc/status', { ids, status });
}
