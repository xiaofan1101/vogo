import { onBeforeUnmount, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { getUserInfoApi } from '#/api';

/** 头像地址失效前提前多久重新读取。 */
const REFRESH_BEFORE_EXPIRY_MS = 60_000;
/** 两次重新读取的最短间隔，防止地址有效期过短时频繁请求。 */
const MIN_REFRESH_INTERVAL_MS = 30_000;
const MS_PER_SECOND = 1000;

/** 距离头像地址过期还有多久需要重新读取；没有头像（没有过期时间）时不需要。 */
export function nextAvatarRefreshDelay(
  expiresAt: number | undefined,
  now = Date.now(),
): null | number {
  if (!expiresAt) return null;
  return Math.max(
    MIN_REFRESH_INTERVAL_MS,
    expiresAt * MS_PER_SECOND - now - REFRESH_BEFORE_EXPIRY_MS,
  );
}

/**
 * 头像是有时效的签名地址：在过期前重新读取用户信息，只换上新的头像地址，页头和个人中心的头像不会失效。
 * 读取失败时保留原地址（请求层已提示原因），下次头像变化时重新安排。
 */
export function useAvatarRefresh(): void {
  const userStore = useUserStore();
  let timer: ReturnType<typeof setTimeout> | undefined;

  function stop() {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
  }

  async function refresh() {
    stop();
    try {
      const info = await getUserInfoApi();
      const current = userStore.userInfo;
      if (!current || current.userId !== info.userId) return;
      userStore.setUserInfo({
        ...current,
        avatar: info.avatar,
        avatarExpiresAt: info.avatarExpiresAt,
      });
    } catch {
      // 头像只是展示，读取失败不影响使用。
    }
  }

  watch(
    () => userStore.userInfo?.avatarExpiresAt,
    (expiresAt) => {
      stop();
      const delay = nextAvatarRefreshDelay(expiresAt);
      if (delay !== null) timer = setTimeout(refresh, delay);
    },
    { immediate: true },
  );
  onBeforeUnmount(stop);
}
