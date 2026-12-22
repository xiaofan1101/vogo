import type { ListOrder } from '#/api/core/list';

import { requestClient } from '#/api/request';

export namespace TenantBackupApi {
  export interface Item {
    id: string;
    tenantId: string;
    /** 租户名称，已删除的租户也有。 */
    tenantName: string;
    type: string;
    status: string;
    driver: string;
    fileName: string;
    size: number;
    error: string;
    remark: string;
    createdBy: number;
    createdAt: string;
    attempts: number;
    startedAt: string;
    finishedAt: string;
    nextAttemptAt: string;
    /** false 时只能下载：租户的数据已清除、正在清除，或租户号重新开通过、备份属于之前的租户 */
    restorable: boolean;
  }
}

export async function getTenantBackupListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: TenantBackupApi.Item[]; total: number }>(
    '/admin/platform/backup/list',
    { params },
  );
}

export async function exportTenantBackupApi(tenantId: string, remark?: string) {
  return requestClient.post<{ id: string; size: number; status: string }>(
    '/admin/platform/backup/export',
    { remark, tenantId },
  );
}

/**
 * 备份只能恢复回它所属的租户。接口只登记恢复任务、让租户进入维护（只能查看、不能修改），由后台任务写回数据，
 * 进度看 getTenantRestoreListApi。
 */
export async function restoreTenantBackupApi(id: string) {
  return requestClient.post<{ id: string; status: string; tenantId: string }>(
    '/admin/platform/backup/restore',
    { id },
  );
}

export namespace TenantRestoreApi {
  /** 恢复后账号名撞上、换了名字的管理员 */
  export interface RenamedAdmin {
    id: string;
    from: string;
    to: string;
  }

  /** 恢复回原租户的任务：queued 排队（含失败后等待重试）、running 恢复中、success 成功、failed 失败 */
  export interface Item {
    id: string;
    tenantId: string;
    backupId: string;
    status: string;
    attempts: number;
    /** 失败或等待重试的原因，已按界面语言翻译 */
    error: string;
    renamedAdmins: RenamedAdmin[];
    createdBy: string;
    createdByName: string;
    createdAt: string;
    startedAt: string;
    finishedAt: string;
    /** 排队中的任务下一次开始的时间 */
    nextAttemptAt: string;
  }
}

export async function getTenantRestoreListApi(params: {
  backupId: string;
  page?: number;
  pageSize?: number;
}) {
  return requestClient.get<{ items: TenantRestoreApi.Item[]; total: number }>(
    '/admin/platform/backup/restore/list',
    { params },
  );
}

export async function downloadTenantBackupApi(id: string) {
  return requestClient.download('/admin/platform/backup/download', {
    params: { id },
  });
}

export namespace TenantMemberRestoreApi {
  /** members 指定会员；changed 备份里有、资料和现在不同的全部会员 */
  export type Scope = 'changed' | 'members';

  export interface Item {
    id: string;
    tenantId: string;
    backupId: string;
    scope: Scope;
    status: string;
    memberCount: number;
    totalCount: number;
    processedCount: number;
    restoredCount: number;
    /** 跳过的项数：整个会员跳过算一项，会员的一列跳过算一项 */
    skippedCount: number;
    attempts: number;
    error: string;
    createdBy: string;
    createdByName: string;
    createdAt: string;
    startedAt: string;
    finishedAt: string;
  }

  export interface Skip {
    memberId: string;
    /** 会员表的列名；整个会员跳过时为空 */
    column: string;
    reason: string;
  }

  export interface Detail extends Item {
    memberIds: string[];
    skips: Skip[];
  }
}

/** 从备份恢复会员资料：由后台任务分批执行，进度看 getMemberRestoreListApi */
export async function createMemberRestoreApi(params: {
  backupId: string;
  memberIds?: string[];
  scope: TenantMemberRestoreApi.Scope;
}) {
  return requestClient.post<{ id: string }>('/admin/platform/backup/member-restore/create', params);
}

export async function getMemberRestoreListApi(params: {
  backupId: string;
  page?: number;
  pageSize?: number;
}) {
  return requestClient.get<{ items: TenantMemberRestoreApi.Item[]; total: number }>(
    '/admin/platform/backup/member-restore/list',
    { params },
  );
}

export async function getMemberRestoreDetailApi(id: string) {
  return requestClient.get<TenantMemberRestoreApi.Detail>(
    '/admin/platform/backup/member-restore/detail',
    { params: { id } },
  );
}
