import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace OperLogApi {
  export interface Item {
    id: string;
    title: string;
    method: string;
    url: string;
    ip: string;
    userAgent: string;
    requestBody: string;
    responseBody: string;
    /** 变更列表（JSON）：请求成功时业务交来的对象类型、编号、动作和改前改后；没有时为空 */
    changeDetail: string;
    /** 操作对象类型（按当前语言显示）和编号；没有时为空 */
    targetType: string;
    targetIds: string[];
    /** 请求的链路编号 */
    traceId: string;
    status: 1 | 2 | 3;
    duration: number;
    userId: string;
    username: string;
    createdAt: string;
  }
  /** 租户详情「最近操作」的一条：操作对象类型和动作编码、操作人、时间 */
  export interface TenantActivity {
    id: string;
    targetType: string;
    action: string;
    username: string;
    createdAt: string;
  }
  /** 操作日志的一个模块：编码和按当前语言显示的名称 */
  export interface ModuleOption {
    label: string;
    value: string;
  }
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    /** 模块编码，取值见 getOperLogModulesApi */
    module?: string;
    /** 操作对象编号，按变更涉及的对象精确匹配 */
    target?: string;
    username?: string;
    status?: number;
    beginTime?: string;
    endTime?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }
}

/** 获取操作日志列表 */
export async function getOperLogListApi(
  params: OperLogApi.ListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: OperLogApi.Item[]; total: number; totalCapped?: boolean }>(
    '/admin/oper-log/list',
    { params, ...options },
  );
}

/** 获取操作日志的全部模块，供按模块筛选 */
export async function getOperLogModulesApi() {
  return requestClient.get<{ items: OperLogApi.ModuleOption[] }>('/admin/oper-log/modules');
}

/** 获取平台对一个租户做过的最近操作（操作日志里操作对象含这个租户的记录，最新的在前，最多 10 条） */
export async function getTenantActivitiesApi(tenantId: string) {
  return requestClient.get<{ items: OperLogApi.TenantActivity[] }>(
    '/admin/oper-log/tenant-activities',
    { params: { tenantId } },
  );
}
