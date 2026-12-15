import type { TenantApi } from '#/api/tenant/tenant';

/** 有创建中的租户时多久刷新一次列表（毫秒）。 */
export const PROVISION_POLL_INTERVAL = 3000;

/** 排队等待和正在创建的都算创建中；创建失败的要平台管理员重试或取消。 */
export function isCreating(item: TenantApi.ProvisionItem): boolean {
  return item.state !== 'failed';
}

/** 上次还在创建中、这次不在列表里的租户：已经建好，租户表格要刷新。 */
export function finishedProvisions(
  previous: TenantApi.ProvisionItem[],
  current: TenantApi.ProvisionItem[],
): string[] {
  const remaining = new Set(current.map((item) => item.id));
  return previous
    .filter((item) => isCreating(item) && !remaining.has(item.id))
    .map((item) => item.id);
}
