import { ref } from 'vue';

/**
 * 维护范围（维护中只能查看、不能修改）：tenant 平台给这个租户单独设的维护，platform 平台整体维护；只从报错得知时是 unknown；
 * 空表示不在维护中。顶部中间的「维护中」（layouts/maintenance-notice）按它显示。
 */
export type TenantMaintenance = '' | 'platform' | 'tenant' | 'unknown';

export const tenantMaintenance = ref<TenantMaintenance>('');

/** 打开页面读到用户信息、或写操作被「维护中」拒绝时调用，顶部的「维护中」随之出现或消失。 */
export function setTenantMaintenance(value: string): void {
  tenantMaintenance.value = (
    ['platform', 'tenant', 'unknown'].includes(value) ? value : ''
  ) as TenantMaintenance;
}
