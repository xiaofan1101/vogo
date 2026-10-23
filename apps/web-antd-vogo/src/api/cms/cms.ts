import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams } from '#/api/core/list';

import { requestClient } from '#/api/request';

export namespace CmsApi {
  export interface ArticleListParams extends ListDateParams {
    keyword?: string;
    type?: string;
    status?: number;
  }

  export interface ArticleItem extends AuditInfo {
    id: string;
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
