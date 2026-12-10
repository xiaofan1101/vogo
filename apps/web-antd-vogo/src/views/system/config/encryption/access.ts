import type { ComputedRef } from 'vue';

import { computed } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { ENCRYPTION_LIST_CODE, PLATFORM_TENANT_ID } from './options';

/**
 * 加密主密钥只对平台租户里有查看权限的账号开放：
 * 系统配置页的「加密主密钥」分组和顶栏的未配置提示都按这个判断。
 */
export function useCanViewEncryption(): ComputedRef<boolean> {
  const userStore = useUserStore();
  const { hasAccessByCodes } = useAccess();
  return computed(
    () =>
      userStore.userInfo?.tenantId === PLATFORM_TENANT_ID &&
      hasAccessByCodes([ENCRYPTION_LIST_CODE]),
  );
}
