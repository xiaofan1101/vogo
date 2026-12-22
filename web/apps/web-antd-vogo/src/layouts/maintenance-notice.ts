import type { ComputedRef } from 'vue';

import type { TenantMaintenance } from '#/utils/tenant-maintenance';

import { computed, onBeforeUnmount, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { getUserInfoApi } from '#/api/core/user';
import { setTenantMaintenance, tenantMaintenance } from '#/utils/tenant-maintenance';

/** 显示「维护中」期间多久再查一次维护状态，维护解除后随之消失。 */
export const MAINTENANCE_RECHECK_INTERVAL_MS = 30_000;

/**
 * 后台顶部中间的「维护中」：打开页面时按用户信息里的维护状态显示；显示期间每 30 秒重新读一次用户信息，维护解除后自动消失。
 * 写操作被「维护中」拒绝时也会立即显示（这时还不知道是租户维护还是平台整体维护）。
 */
export function useMaintenanceNotice(): {
  scope: ComputedRef<TenantMaintenance>;
  visible: ComputedRef<boolean>;
} {
  const userStore = useUserStore();
  let timer: ReturnType<typeof setTimeout> | undefined;
  function stop() {
    if (timer) clearTimeout(timer);
    timer = undefined;
  }
  async function recheck() {
    timer = undefined;
    try {
      const info = await getUserInfoApi();
      setTenantMaintenance(info.tenantMaintenance || '');
    } catch {
      // 读取失败时保持现状，下次再查（请求层已提示错误）。
    }
    schedule();
  }
  function schedule() {
    stop();
    if (tenantMaintenance.value) timer = setTimeout(recheck, MAINTENANCE_RECHECK_INTERVAL_MS);
  }
  watch(
    () => userStore.userInfo?.tenantMaintenance,
    (value) => setTenantMaintenance(value || ''),
    { immediate: true },
  );
  watch(tenantMaintenance, schedule, { immediate: true });
  onBeforeUnmount(stop);
  return {
    scope: computed(() => tenantMaintenance.value),
    visible: computed(() => Boolean(tenantMaintenance.value)),
  };
}
