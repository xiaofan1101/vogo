import { readonly, ref } from 'vue';

/** 租户维护中（后端 tenancy.tenant_in_maintenance）：会员只能查看、不能修改。 */
export const TENANT_MAINTENANCE_REASON = 'tenancy.tenant_in_maintenance';

const inMaintenance = ref(false);

/** 租户在维护中（平台给这个租户设了维护，或平台整体维护）时为 true，门户顶部显示提示条。 */
export const tenantInMaintenance = readonly(inMaintenance);

/** 会员中心读到维护状态，或修改被「维护中」拒绝时调用。 */
export function setTenantInMaintenance(value: boolean): void {
  inMaintenance.value = value;
}
