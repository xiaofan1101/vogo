import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export namespace TenantPackageApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    code: string;
    maxUsers: number;
    maxStorage: number;
    monthlyPriceCents: number;
    /** 是否允许租户自定义品牌；关闭时租户使用平台品牌。 */
    allowCustomBrand: boolean;
    status: number;
    sort: number;
    remark: string;
    tenantCount: number;
  }
  export interface Detail {
    id: string;
    name: string;
    code: string;
    version: number;
    maxUsers: number;
    maxStorage: number;
    monthlyPriceCents: number;
    /** 是否允许租户自定义品牌；关闭时租户使用平台品牌。 */
    allowCustomBrand: boolean;
    menuIds: number[];
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    name?: string;
    code?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    maxUsers?: number;
    maxStorage?: number;
    monthlyPriceCents?: number;
    allowCustomBrand?: boolean;
    menuIds?: number[];
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface SyncPreview {
    packageId: string;
    packageVersion: number;
    tenantCount: number;
    menuCount: number;
    menuIds: number[];
  }
  export interface SyncResult {
    tenantCount: number;
  }
}

/** 获取套餐列表 */
export async function getTenantPackageListApi(params: TenantPackageApi.ListParams) {
  return requestClient.get<{ items: TenantPackageApi.Item[]; total: number }>(
    '/admin/platform/package/list',
    { params },
  );
}

/** 获取套餐详情 */
export async function getTenantPackageDetailApi(id: string) {
  return requestClient.get<TenantPackageApi.Detail>('/admin/platform/package/detail', {
    params: { id },
  });
}

/** 新增套餐 */
export async function createTenantPackageApi(data: CreatePayload<TenantPackageApi.EditParams>) {
  return requestClient.post('/admin/platform/package/create', data);
}

/** 修改套餐 */
export async function updateTenantPackageApi(data: UpdatePayload<TenantPackageApi.EditParams>) {
  return requestClient.post('/admin/platform/package/update', data);
}

/** 删除套餐 */
export async function deleteTenantPackageApi(ids: string[]) {
  return requestClient.post('/admin/platform/package/delete', { ids });
}

/** 设置套餐状态 */
export async function setTenantPackageStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/platform/package/status', { ids, status });
}

/** 预览套餐同步影响 */
export async function previewTenantPackageSyncApi(id: string) {
  return requestClient.get<TenantPackageApi.SyncPreview>('/admin/platform/package/sync-preview', {
    params: { id },
  });
}

/** 同步套餐菜单到关联租户 */
export async function syncTenantPackageApi(id: string, removeMissing = false) {
  return requestClient.post<TenantPackageApi.SyncResult>('/admin/platform/package/sync', {
    id,
    removeMissing,
  });
}
