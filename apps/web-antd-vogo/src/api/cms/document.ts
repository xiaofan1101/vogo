import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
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

export function createCmsDocumentCategoryApi(
  data: CreatePayload<Partial<CmsDocumentApi.CategoryItem>>,
) {
  return requestClient.post('/admin/cms/doc/category/create', data);
}

export function updateCmsDocumentCategoryApi(
  data: UpdatePayload<Partial<CmsDocumentApi.CategoryItem>>,
) {
  return requestClient.post('/admin/cms/doc/category/update', data);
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

export function createCmsDocumentApi(data: CreatePayload<Partial<CmsDocumentApi.DocumentItem>>) {
  return requestClient.post('/admin/cms/doc/create', data);
}

export function updateCmsDocumentApi(data: UpdatePayload<Partial<CmsDocumentApi.DocumentItem>>) {
  return requestClient.post('/admin/cms/doc/update', data);
}

export function deleteCmsDocumentApi(ids: string[]) {
  return requestClient.post('/admin/cms/doc/delete', { ids });
}

export function setCmsDocumentStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/doc/status', { ids, status });
}
