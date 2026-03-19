import { requestClient } from "#/api/request";

export namespace TenantPackageApi {
  export interface Item {
    id: string;
    name: string;
    code: string;
    maxUsers: number;
    maxStorage: number;
    maxApps: number;
    status: number;
    sort: number;
    remark: string;
    tenantCount: number;
    createdAt: string;
  }
  export interface Detail {
    id: string;
    name: string;
    code: string;
    maxUsers: number;
    maxStorage: number;
    maxApps: number;
    menuIds: number[];
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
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
    maxApps?: number;
    menuIds?: number[];
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取套餐列表 */
export async function getTenantPackageListApi(params: TenantPackageApi.ListParams) {
  return requestClient.get<{ items: TenantPackageApi.Item[]; total: number }>(
    "/admin/tenant/package/list",
    { params },
  );
}

/** 获取套餐详情 */
export async function getTenantPackageDetailApi(id: string) {
  return requestClient.get<TenantPackageApi.Detail>("/admin/tenant/package/detail", {
    params: { id },
  });
}

/** 编辑套餐 */
export async function editTenantPackageApi(data: TenantPackageApi.EditParams) {
  return requestClient.post("/admin/tenant/package/edit", data);
}

/** 删除套餐 */
export async function deleteTenantPackageApi(ids: string[]) {
  return requestClient.post("/admin/tenant/package/delete", { ids });
}

/** 设置套餐状态 */
export async function setTenantPackageStatusApi(id: string, status: number) {
  return requestClient.post("/admin/tenant/package/status", { id, status });
}
