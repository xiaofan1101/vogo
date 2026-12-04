import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace TenantApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    packageId: string;
    packageName: string;
    contactName: string;
    contactPhone: string;
    domain: string;
    expireAt: string;
    status: number;
    sort: number;
  }
  export interface Detail {
    id: string;
    name: string;
    packageId: string;
    packageName: string;
    contactName: string;
    contactPhone: string;
    contactEmail: string;
    domain: string;
    expireAt: string;
    graceDays: number;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
    quotas: QuotaInfo[];
  }
  export interface QuotaInfo {
    key: string;
    packageValue: number;
    overrideValue: null | number;
    currentUsage: number;
    limit: number;
    percent: number;
    warnLevel: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    id?: string;
    packageId?: string;
    status?: number;
    contactName?: string;
  }
  export interface EditParams {
    id?: string;
    name: string;
    packageId: string;
    contactName: string;
    contactPhone?: string;
    contactEmail?: string;
    domain?: string;
    expireAt: string;
    graceDays?: number;
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface EditResult {
    id?: string;
    adminPassword?: string;
  }
  export interface QuotaParam {
    key: string;
    value: null | number;
  }
  export interface Stats {
    userCount: number;
    storageUsage: number;
  }
  export interface RenewResult {
    expireAt: string;
  }
  /** 平台可为其重置密码的租户用户 */
  export interface AdminCandidate {
    userId: string;
    username: string;
    realName: string;
    status: number;
    /** 是否持有租户内置的「租户管理员」角色 */
    isTenantAdmin: boolean;
  }
  export interface AdminCandidates {
    items: AdminCandidate[];
    /** 租户没有可识别的租户管理员时为 true，列出的是全部启用的本地用户 */
    fallbackAll: boolean;
  }
  /** 重置结果：临时密码只在这次响应里出现 */
  export interface AdminPasswordResetResult {
    userId: string;
    username: string;
    temporaryPassword: string;
    /** 账号原来开启了二次验证，已随重置一并清除 */
    mfaCleared: boolean;
    /** 租户原来设了后台登录 IP 白名单，已按请求清空 */
    ipAllowlistCleared?: boolean;
  }
  export interface RenewRecord {
    id: string;
    tenantId: string;
    months: number;
    oldExpireAt: string;
    newExpireAt: string;
    operatorId: string;
    remark: string;
    createdAt: string;
  }
}

/** 获取租户列表 */
export async function getTenantListApi(params: TenantApi.ListParams) {
  return requestClient.get<{ items: TenantApi.Item[]; total: number }>(
    '/admin/platform/tenant/list',
    {
      params,
    },
  );
}

/** 获取租户详情 */
export async function getTenantDetailApi(id: string) {
  return requestClient.get<TenantApi.Detail>('/admin/platform/tenant/detail', {
    params: { id },
  });
}

/** 编辑租户 */
export async function editTenantApi(data: TenantApi.EditParams) {
  return requestClient.post<TenantApi.EditResult>('/admin/platform/tenant/edit', data);
}

/** 删除租户 */
export async function deleteTenantApi(ids: string[]) {
  return requestClient.post('/admin/platform/tenant/delete', { ids });
}

/** 设置租户状态 */
export async function setTenantStatusApi(id: string, status: number) {
  return requestClient.post('/admin/platform/tenant/status', { id, status });
}

/**
 * 后台限流倍率配额项：租户每类后台请求的额度 = 每账号额度 × 倍率。
 * 默认值和取值范围与后端 ratelimit.DefaultTenantScale / MinTenantScale / MaxTenantScale 一致，保存时由后端校验。
 */
export const TENANT_RATE_LIMIT_SCALE = {
  default: 10,
  key: 'rate_limit_scale',
  max: 1000,
  min: 1,
} as const;

/** 更新租户配额覆盖 */
export async function editTenantQuotaApi(tenantId: string, quotas: TenantApi.QuotaParam[]) {
  return requestClient.post('/admin/platform/tenant/quota', { tenantId, quotas });
}

/** 获取租户统计 */
export async function getTenantStatsApi(id: string) {
  return requestClient.get<TenantApi.Stats>('/admin/platform/tenant/stats', {
    params: { id },
  });
}

/** 租户续费 */
export async function renewTenantApi(id: string, months: number, remark?: string) {
  return requestClient.post<TenantApi.RenewResult>('/admin/platform/tenant/renew', {
    id,
    months,
    remark,
  });
}

/** 获取租户续费记录 */
export async function getTenantRenewRecordsApi(tenantId: string, page = 1, pageSize = 10) {
  return requestClient.get<{ items: TenantApi.RenewRecord[]; total: number }>(
    '/admin/platform/tenant/renew-records',
    {
      params: { page, pageSize, tenantId },
    },
  );
}

/** 列出可重置密码的租户管理员 */
export async function getTenantAdminsApi(tenantId: string): Promise<TenantApi.AdminCandidates> {
  return requestClient.get<TenantApi.AdminCandidates>('/admin/platform/tenant/admins', {
    params: { tenantId },
  });
}

/** 为租户管理员生成只显示一次的临时密码 */
/** clearIpAllowlist：同时清空租户的后台登录 IP 白名单（名单设错、管理员进不了后台时用）。 */
export async function resetTenantAdminPasswordApi(
  tenantId: string,
  userId: string,
  clearIpAllowlist = false,
): Promise<TenantApi.AdminPasswordResetResult> {
  return requestClient.post<TenantApi.AdminPasswordResetResult>(
    '/admin/platform/tenant/admin-password/reset',
    { clearIpAllowlist, tenantId, userId },
  );
}
