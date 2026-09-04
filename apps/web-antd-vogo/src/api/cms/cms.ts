import { requestClient } from '#/api/request';

export namespace CmsApi {
  export interface CategoryItem {
    id: string;
    pid: string;
    name: string;
    slug: string;
    type: string;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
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

  export interface ArticleItem {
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
    createdAt: string;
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

  export interface BlockItem {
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
    createdAt: string;
  }

  export interface PageItem {
    id: string;
    title: string;
    slug: string;
    status: number;
    sort: number;
    seoTitle: string;
    seoKeywords: string;
    seoDescription: string;
    remark: string;
    createdAt: string;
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

export async function getCmsCategoryListApi(params: Record<string, any>) {
  return requestClient.get<{ items: CmsApi.CategoryItem[]; total: number }>(
    '/admin/cms/category/list',
    { params },
  );
}

export async function editCmsCategoryApi(data: CmsApi.CategoryEditParams) {
  return requestClient.post('/admin/cms/category/edit', data);
}

export async function deleteCmsCategoryApi(ids: string[]) {
  return requestClient.post('/admin/cms/category/delete', { ids });
}

export async function getCmsArticleListApi(params: Record<string, any>) {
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

export async function getCmsPageListApi(params: Record<string, any>) {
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

export async function getCmsBlockListApi(params: Record<string, any>) {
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
