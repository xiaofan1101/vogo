import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';
import { stepUpPost } from '#/api/step-up';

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
    /** 平台给这个租户单独设了维护（只能查看、不能修改；归档、删除只认这种维护） */
    maintenance: boolean;
    /** 进入维护的时间 */
    maintenanceStartedAt: string;
    /** 设维护的平台用户的账号名 */
    maintenanceStartedByName: string;
    /**
     * 这次维护开始之后最近一次删除前归档：空表示还没有归档；archiving 排队或进行中；ready 已完成，可以删除；
     * failed 失败，archiveError 是原因，可以重新归档
     */
    archiveState: '' | 'archiving' | 'failed' | 'ready';
    archiveError: string;
    /** 有排队或进行中的备份、归档或恢复：这时不能解除维护、不能删除 */
    taskRunning: boolean;
  }
  /** 租户列表：platformMaintenance 为 true 时平台整体维护中，后两项是进入维护的时间和设维护的人 */
  export interface ListResult {
    items: Item[];
    total: number;
    platformMaintenance: boolean;
    platformMaintenanceStartedAt: string;
    platformMaintenanceStartedByName: string;
  }
  /** 编辑表单的初值：列表行和详情都带这些字段，从详情里点编辑时直接用详情。 */
  export type EditRecord = Pick<
    Detail,
    'contactName' | 'contactPhone' | 'domain' | 'expireAt' | 'id' | 'name' | 'packageId' | 'status'
  >;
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
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    name?: string;
    id?: string;
    packageId?: string;
    status?: number;
    contactName?: string;
  }
  export interface EditParams {
    /** 编辑、重新开通时的租户号；新增时不传，由系统生成。 */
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
    remark?: string;
    /** 新增时一起设置的配额覆盖值（只在新增时使用，编辑时走配额接口） */
    quotas?: QuotaParam[];
    /** 用数据已清除的租户的原租户号重新开通一个全新的租户（id 必须是这样的租户），不带任何旧数据 */
    reprovision?: boolean;
  }
  /** 数据已清除的租户只能下载已有备份，可以用原租户号重新开通 */
  export interface PurgedItem {
    id: string;
    name: string;
    /** 删除前归档完成的时间，也就是删除的时间 */
    archivedAt: string;
  }
  export interface PurgedListParams {
    keyword?: string;
    page?: number;
    pageSize?: number;
  }
  /** 新增时返回租户号和只显示一次的管理员初始密码；租户在后台创建（provisioning 为 true），建好后才出现在列表里 */
  export interface EditResult {
    id?: string;
    adminPassword?: string;
    provisioning?: boolean;
  }
  /** 创建中（pending 排队、running 正在创建）或创建失败（failed）的租户 */
  export type ProvisionState = 'failed' | 'pending' | 'running';
  export interface ProvisionItem {
    id: string;
    name: string;
    state: ProvisionState;
    /** 最近一次失败的原因（按界面语言），没有失败过时为空 */
    error: string;
    createdAt: string;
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
    /** platform 平台续费、order 续费订单付款 */
    source: 'order' | 'platform';
    /** 付款续费的订单号，平台续费为空 */
    orderNo: string;
    /** 续费前的到期时间，空表示原来长期有效 */
    oldExpireAt: string;
    newExpireAt: string;
    operatorId: string;
    /** 操作人显示名；支付回调自动续费没有操作人 */
    operatorName: string;
    remark: string;
    createdAt: string;
  }
}

/** 获取租户列表 */
export async function getTenantListApi(params: TenantApi.ListParams) {
  return requestClient.get<TenantApi.ListResult>('/admin/platform/tenant/list', {
    params,
  });
}

/** 获取租户详情 */
export async function getTenantDetailApi(id: string) {
  return requestClient.get<TenantApi.Detail>('/admin/platform/tenant/detail', {
    params: { id },
  });
}

/** 新增租户 */
export async function createTenantApi(data: CreatePayload<TenantApi.EditParams>) {
  return requestClient.post<TenantApi.EditResult>('/admin/platform/tenant/create', data);
}

/** 修改租户 */
export async function updateTenantApi(data: UpdatePayload<TenantApi.EditParams>) {
  return requestClient.post<TenantApi.EditResult>('/admin/platform/tenant/update', data);
}

/** 获取创建中和创建失败的租户（不分页，按提交时间排） */
export async function getTenantProvisionListApi() {
  return requestClient.get<{ items: TenantApi.ProvisionItem[] }>(
    '/admin/platform/tenant/provision/list',
  );
}

/** 获取数据已清除的租户（按删除时间倒序） */
export async function getPurgedTenantListApi(params: TenantApi.PurgedListParams) {
  return requestClient.get<{ items: TenantApi.PurgedItem[]; total: number }>(
    '/admin/platform/tenant/purged/list',
    { params },
  );
}

/** 重试创建失败的租户 */
export async function retryTenantProvisionApi(id: string) {
  return requestClient.post('/admin/platform/tenant/provision/retry', { id });
}

/** 取消创建租户：排队和创建失败的可以取消，正在创建的后端会拒绝 */
export async function cancelTenantProvisionApi(id: string) {
  return requestClient.post('/admin/platform/tenant/provision/cancel', { id });
}

/** 删除租户：只能删除单独设了维护、并且这次维护开始之后归档完成的租户，删除立即执行 */
export async function deleteTenantApi(ids: string[]) {
  return requestClient.post('/admin/platform/tenant/delete', { ids });
}

/** 删除前归档：租户要单独设了维护；接口只排归档就返回，归档完成后才能删除 */
export async function archiveTenantApi(id: string) {
  return requestClient.post<{ backupId: string }>('/admin/platform/tenant/archive', { id });
}

/**
 * 进入维护时后端先等进行中的修改结束，最多 60 秒，等不到就报错、不进入维护。请求超时要比它长，
 * 否则页面先报超时、断开连接，后端跟着放弃，管理员看不到「请稍后再试」的提示。
 */
const MAINTENANCE_REQUEST_TIMEOUT = 90_000;

/** 平台整体进入维护或解除：平台租户以外的全部租户只能查看、不能修改 */
export async function setPlatformMaintenanceApi(maintenance: boolean) {
  return requestClient.post(
    '/admin/platform/tenant/platform-maintenance',
    { maintenance },
    { timeout: MAINTENANCE_REQUEST_TIMEOUT },
  );
}

/** 把租户设为维护（只能查看、不能修改）或解除维护 */
export async function setTenantMaintenanceApi(id: string, maintenance: boolean) {
  return requestClient.post(
    '/admin/platform/tenant/maintenance',
    { id, maintenance },
    { timeout: MAINTENANCE_REQUEST_TIMEOUT },
  );
}

/** 设置租户状态 */
export function batchSetTenantStatusApi(ids: string[], status: 1 | 2) {
  return requestClient.post('/admin/platform/tenant/batch-status', { ids, status });
}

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
export async function updateTenantQuotaApi(tenantId: string, quotas: TenantApi.QuotaParam[]) {
  return requestClient.post('/admin/platform/tenant/quota', { tenantId, quotas });
}

/** 获取租户统计 */
export async function getTenantStatsApi(id: string) {
  return requestClient.get<TenantApi.Stats>('/admin/platform/tenant/stats', {
    params: { id },
  });
}

/** 租户续费：expireAt 是续费后的到期时间，带时区偏移的 RFC 3339 */
export async function renewTenantApi(id: string, expireAt: string, remark?: string) {
  return requestClient.post<TenantApi.RenewResult>('/admin/platform/tenant/renew', {
    expireAt,
    id,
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
  return stepUpPost<TenantApi.AdminPasswordResetResult>(
    '/admin/platform/tenant/admin-password/reset',
    { clearIpAllowlist, tenantId, userId },
  );
}
