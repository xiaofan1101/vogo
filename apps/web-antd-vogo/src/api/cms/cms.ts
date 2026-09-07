import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams } from '#/api/core/list';

import { requestClient } from '#/api/request';

export namespace CmsApi {
  export interface BlockListParams extends ListDateParams {
    keyword?: string;
    pageSlug?: string;
    status?: number;
  }

  export interface PageListParams extends ListDateParams {
    keyword?: string;
    status?: number;
  }

  export interface ArticleListParams extends ListDateParams {
    keyword?: string;
    categoryId?: string;
    type?: string;
    status?: number;
  }

  export interface CategoryListParams extends ListDateParams {
    keyword?: string;
    type?: string;
    status?: number;
  }

  export interface CategoryItem extends AuditInfo {
    id: string;
    pid: string;
    name: string;
    slug: string;
    type: string;
    status: number;
    sort: number;
    remark: string;
  }

  export interface CategoryEditParams {
    id?: string;
    pid?: string;
    name: string;
    slug?: string;
    type?: string;
    status?: number;
    sort?: number;
    remark?: string;
  }

  export interface ArticleItem extends AuditInfo {
    id: string;
    categoryId: string;
    categoryName: string;
    title: string;
    slug: string;
    summary: string;
    content: string;
    cover: string;
    type: string;
    status: number;
    sort: number;
    seoTitle: string;
    seoKeywords: string;
    seoDescription: string;
    publishedAt: string;
  }

  export interface ArticleEditParams {
    id?: string;
    categoryId?: string;
    title: string;
    slug?: string;
    summary?: string;
    content?: string;
    cover?: string;
    type?: string;
    status?: number;
    sort?: number;
    seoTitle?: string;
    seoKeywords?: string;
    seoDescription?: string;
  }

  export interface BlockItem extends AuditInfo {
    id: string;
    pageSlug: string;
    code: string;
    title: string;
    subtitle: string;
    content: string;
    image: string;
    linkUrl: string;
    extra: Record<string, any>;
    status: number;
    sort: number;
  }

  export interface PageItem extends AuditInfo {
    id: string;
    title: string;
    slug: string;
    status: number;
    sort: number;
    seoTitle: string;
    seoKeywords: string;
    seoDescription: string;
    remark: string;
  }

  export interface PageEditParams {
    id?: string;
    title: string;
    slug?: string;
    status?: number;
    sort?: number;
    seoTitle?: string;
    seoKeywords?: string;
    seoDescription?: string;
    remark?: string;
  }

  export interface BlockEditParams {
    id?: string;
    pageSlug?: string;
    code: string;
    title: string;
    subtitle?: string;
    content?: string;
    image?: string;
    linkUrl?: string;
    extra?: Record<string, any>;
    status?: number;
    sort?: number;
  }
}

export async function getCmsCategoryListApi(params: CmsApi.CategoryListParams) {
  return requestClient.get<{ items: CmsApi.CategoryItem[]; total: number }>(
    '/admin/cms/category/list',
    { params },
  );
}

export function setCmsCategoryStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/category/status', { ids, status });
}

export async function editCmsCategoryApi(data: CmsApi.CategoryEditParams) {
  return requestClient.post('/admin/cms/category/edit', data);
}

export async function deleteCmsCategoryApi(ids: string[]) {
  return requestClient.post('/admin/cms/category/delete', { ids });
}

export async function getCmsArticleListApi(params: CmsApi.ArticleListParams) {
  return requestClient.get<{ items: CmsApi.ArticleItem[]; total: number }>(
    '/admin/cms/article/list',
    { params },
  );
}

export async function editCmsArticleApi(data: CmsApi.ArticleEditParams) {
  return requestClient.post('/admin/cms/article/edit', data);
}

export async function deleteCmsArticleApi(ids: string[]) {
  return requestClient.post('/admin/cms/article/delete', { ids });
}

export async function setCmsArticleStatusApi(id: string, status: number) {
  return requestClient.post('/admin/cms/article/status', { id, status });
}

export function setCmsPageStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/page/status', { ids, status });
}

export function setCmsBlockStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/block/status', { ids, status });
}

export async function getCmsPageListApi(params: CmsApi.PageListParams) {
  return requestClient.get<{ items: CmsApi.PageItem[]; total: number }>('/admin/cms/page/list', {
    params,
  });
}

export async function editCmsPageApi(data: CmsApi.PageEditParams) {
  return requestClient.post('/admin/cms/page/edit', data);
}

export async function deleteCmsPageApi(ids: string[]) {
  return requestClient.post('/admin/cms/page/delete', { ids });
}

export async function getCmsBlockListApi(params: CmsApi.BlockListParams) {
  return requestClient.get<{ items: CmsApi.BlockItem[]; total: number }>('/admin/cms/block/list', {
    params,
  });
}

export async function editCmsBlockApi(data: CmsApi.BlockEditParams) {
  return requestClient.post('/admin/cms/block/edit', data);
}

export async function deleteCmsBlockApi(ids: string[]) {
  return requestClient.post('/admin/cms/block/delete', { ids });
}
