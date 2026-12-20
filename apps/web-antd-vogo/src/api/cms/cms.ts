import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace CmsApi {
  export interface ArticleListParams extends ListDateParams {
    keyword?: string;
    status?: number;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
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
    status?: number;
    sort?: number;
    seoTitle?: string;
    seoKeywords?: string;
    seoDescription?: string;
  }
}

export async function getCmsArticleListApi(
  params: CmsApi.ArticleListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: CmsApi.ArticleItem[]; total: number; totalCapped?: boolean }>(
    '/admin/cms/article/list',
    { params, ...options },
  );
}

export async function createCmsArticleApi(data: CreatePayload<CmsApi.ArticleEditParams>) {
  return requestClient.post('/admin/cms/article/create', data);
}

export async function updateCmsArticleApi(data: UpdatePayload<CmsApi.ArticleEditParams>) {
  return requestClient.post('/admin/cms/article/update', data);
}

export async function deleteCmsArticleApi(ids: string[]) {
  return requestClient.post('/admin/cms/article/delete', { ids });
}

export async function setCmsArticleStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cms/article/status', { ids, status });
}
