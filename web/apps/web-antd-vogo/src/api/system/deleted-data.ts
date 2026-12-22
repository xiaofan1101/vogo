import { requestClient } from '#/api/request';

export namespace DeletedDataApi {
  export type ViewMode = 'bottom' | 'inline' | 'right';
  export type Action = 'purge' | 'restore';
  export interface Item {
    id: string;
    values: Record<string, string>;
    deletedAt: string;
    deletedBy: string;
    restoreBlockedReason: string;
    purgeBlockedReason?: string;
  }
  export interface ListParams {
    resource: string;
    targetTenantId?: string;
    keyword?: string;
    page: number;
    pageSize: number;
  }
  export interface MutationParams {
    resource: string;
    targetTenantId?: string;
    ids: string[];
  }
  export interface Preview {
    deferred?: boolean;
    records: number;
    relatedCount: number;
  }
}

export function getDeletedDataListApi(params: DeletedDataApi.ListParams) {
  return requestClient.get<{
    items: DeletedDataApi.Item[];
    total: number;
    viewMode: DeletedDataApi.ViewMode;
  }>('/admin/deleted-data/list', { params });
}

export function previewDeletedDataApi(
  data: DeletedDataApi.MutationParams & { action: DeletedDataApi.Action },
) {
  return requestClient.post<DeletedDataApi.Preview>('/admin/deleted-data/preview', data);
}

export function restoreDeletedDataApi(data: DeletedDataApi.MutationParams) {
  return requestClient.post('/admin/deleted-data/restore', data);
}

export function purgeDeletedDataApi(data: DeletedDataApi.MutationParams) {
  return requestClient.post('/admin/deleted-data/purge', data);
}
