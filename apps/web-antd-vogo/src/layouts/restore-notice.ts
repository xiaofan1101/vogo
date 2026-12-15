import type { ComputedRef } from 'vue';

import { computed, onBeforeUnmount, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { getUserInfoApi } from '#/api/core/user';
import { tenantRestoringReason as reason, setTenantRestoring } from '#/utils/tenant-restoring';

/** 显示提示条期间多久再查一次维护状态，恢复结束后提示条随之消失。 */
export const RESTORE_RECHECK_INTERVAL_MS = 30_000;

/**
 * 租户后台顶部的「租户正在恢复数据，只能查看」提示条：打开页面时按用户信息里的维护状态显示；显示期间每 30 秒
 * 重新读一次用户信息，恢复结束后自动消失（恢复回原租户结束时管理员都要重新登录，提示条随页面重新加载消失）。
 */
export function useRestoreNotice(): { reason: ComputedRef<string>; visible: ComputedRef<boolean> } {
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
      setTenantRestoring(info.tenantMaintenanceReason || '');
    } catch {
      // 读取失败时保持现状，下次再查（请求层已提示错误）。
    }
    schedule();
  }

  function schedule() {
    stop();
    if (reason.value) timer = setTimeout(recheck, RESTORE_RECHECK_INTERVAL_MS);
  }

  watch(
    () => userStore.userInfo?.tenantMaintenanceReason,
    (value) => setTenantRestoring(value || ''),
    { immediate: true },
  );
  watch(reason, schedule, { immediate: true });
  onBeforeUnmount(stop);

  return { reason: computed(() => reason.value), visible: computed(() => Boolean(reason.value)) };
}
