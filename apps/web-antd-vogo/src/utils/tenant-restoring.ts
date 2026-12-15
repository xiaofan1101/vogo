import { ref } from 'vue';

/**
 * 租户在恢复数据（维护中，只能查看、不能修改）的原因：restore 恢复回原租户，member_restore 从备份恢复会员资料；
 * 只从报错得知时是 unknown；空表示不在维护中。顶部提示条（layouts/restore-notice）按它显示。
 */
export const tenantRestoringReason = ref('');

/** 打开页面读到用户信息、或写操作被「租户正在恢复数据」拒绝时调用，提示条随之出现或消失。 */
export function setTenantRestoring(value: string): void {
  tenantRestoringReason.value = value;
}
