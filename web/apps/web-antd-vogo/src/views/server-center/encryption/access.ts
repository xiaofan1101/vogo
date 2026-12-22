import type { ComputedRef } from 'vue';

import { computed } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { ENCRYPTION_LIST_CODE, PLATFORM_TENANT_ID } from './options';

/**
 * 加密主密钥只对平台租户里有查看权限的账号开放（权限码前缀 server-center: 只属于平台）：
 * 顶栏的未配置提示按这个判断要不要读取加密状态。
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
