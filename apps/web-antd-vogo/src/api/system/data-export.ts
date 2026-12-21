import type { ListOrder } from '#/api/core/list';

import { requestClient } from '#/api/request';

/** 数据导出：租户把本租户的全部数据和附件打成一个 zip 下载。租户由登录凭证决定。 */
export namespace DataExportApi {
  /** queued 排队中、running 导出中、success 已完成、failed 失败、expired 已过保留期（文件已删除或即将删除） */
  export type Status = 'expired' | 'failed' | 'queued' | 'running' | 'success';

  export interface Item {
    createdAt: string;
    createdBy: string;
    createdByName: string;
    /** 已成功且未过保留期时为 true */
    downloadable: boolean;
    /** 只在失败时有值 */
    error: string;
    /** 文件过期时间，UTC RFC3339 */
    expiresAt: string;
    finishedAt: string;
    id: string;
    /** 文件大小，字节 */
    size: number;
    status: Status;
  }

  export interface ListParams extends ListOrder {
    page: number;
    pageSize: number;
  }

  export interface ListResult {
    items: Item[];
    /** 导出文件保留天数（系统参数 export.retentionDays） */
    retentionDays: number;
    /** 本租户有没有排队或执行中的导出（不只看这一页）。 */
    hasUnfinished: boolean;
    total: number;
  }

  export interface CreateResult {
    id: string;
    status: Status;
  }
}

export async function getDataExportListApi(
  params: DataExportApi.ListParams,
): Promise<DataExportApi.ListResult> {
  return requestClient.get<DataExportApi.ListResult>('/admin/data-export/list', { params });
}

export async function createDataExportApi(): Promise<DataExportApi.CreateResult> {
  return requestClient.post<DataExportApi.CreateResult>('/admin/data-export/create');
}

export async function downloadDataExportApi(id: string): Promise<Blob> {
  return requestClient.download('/admin/data-export/download', { params: { id } });
}
