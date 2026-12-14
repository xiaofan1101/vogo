import type { ComputedRef } from 'vue';

import { computed, ref, watch } from 'vue';

import { getEncryptionStatusApi } from '#/api/server-center/encryption';
import { useCanViewEncryption } from '#/views/server-center/encryption/access';

/** 加密主密钥是否已配置；undefined 表示还没查到。进入后台时查一次，「Server中心 → 加密主密钥」页读到新状态时更新。 */
const configured = ref<boolean>();

/** 「Server中心 → 加密主密钥」页读到（或保存后重新读到）状态时调用，顶部提示随之出现或消失。 */
export function setEncryptionConfigured(value: boolean): void {
  configured.value = value;
}

/**
 * 未配置加密主密钥时后台顶部的提示：只对平台租户里能查看加密主密钥的账号显示。
 * 进入后台（布局挂载、或登录后拿到权限）时查一次状态；读取失败时不显示（请求层已提示错误）。
 */
export function useEncryptionNotice(): { visible: ComputedRef<boolean> } {
  const canView = useCanViewEncryption();

  watch(
    canView,
    (allowed) => {
      configured.value = undefined;
      if (!allowed) return;
      getEncryptionStatusApi()
        .then((status) => setEncryptionConfigured(status.configured))
        .catch(() => {});
    },
    { immediate: true },
  );

  return { visible: computed(() => canView.value && configured.value === false) };
}
