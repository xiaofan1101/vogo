import { readonly, ref } from 'vue';

/** 租户正在恢复数据（后端 tenancy.tenant_restoring）：会员只能查看、不能修改。 */
export const TENANT_RESTORING_REASON = 'tenancy.tenant_restoring';

const restoring = ref(false);

/** 租户在恢复数据（维护中）时为 true，门户顶部显示提示条。 */
export const tenantRestoring = readonly(restoring);

/** 会员中心读到维护状态，或修改被「租户正在恢复数据」拒绝时调用。 */
export function setTenantRestoring(value: boolean): void {
  restoring.value = value;
}
