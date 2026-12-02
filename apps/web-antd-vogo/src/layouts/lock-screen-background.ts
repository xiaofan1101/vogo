import type { Ref } from 'vue';

import type { LockScreenBackground } from '@vben/layouts';

import type { LockScreenApi } from '#/api/core/lock-screen';

import { onBeforeUnmount, ref, watch } from 'vue';

import { getLockScreenBackgroundApi } from '#/api/core/lock-screen';

/** 图片地址失效前提前多久重新获取。 */
const REFRESH_BEFORE_EXPIRY_MS = 60_000;
/** 两次重新获取的最短间隔，防止地址有效期过短时频繁请求。 */
const MIN_REFRESH_INTERVAL_MS = 30_000;
const MS_PER_SECOND = 1000;

export function toLockScreenBackground(data: LockScreenApi.Background): LockScreenBackground {
  return {
    color: data.color,
    images: data.images.map(({ id, url }) => ({ id, url })),
    intervalSeconds: data.intervalSeconds,
    mode: data.mode,
    playMode: data.playMode,
  };
}

/** 距离最早失效的图片地址过期还有多久需要重新获取；没有图片时不需要。 */
export function nextRefreshDelay(images: LockScreenApi.Image[], now = Date.now()): null | number {
  if (images.length === 0) return null;
  const earliest = Math.min(...images.map((image) => image.expiresAt)) * MS_PER_SECOND;
  return Math.max(MIN_REFRESH_INTERVAL_MS, earliest - now - REFRESH_BEFORE_EXPIRY_MS);
}

/** 锁屏期间加载背景，并在图片地址过期前刷新；解锁后停止。加载失败时锁屏用主题色。 */
export function useLockScreenBackground(
  isLocked: () => boolean,
): Ref<LockScreenBackground | undefined> {
  const background = ref<LockScreenBackground>();
  let timer: ReturnType<typeof setTimeout> | undefined;

  function stop() {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
  }

  async function load() {
    stop();
    try {
      const data = await getLockScreenBackgroundApi();
      if (!isLocked()) return;
      background.value = toLockScreenBackground(data);
      const delay = nextRefreshDelay(data.images);
      if (delay !== null) timer = setTimeout(load, delay);
    } catch {
      // 请求层已提示失败原因；背景只是装饰，失败时退回主题色，锁屏和解锁不受影响。
      background.value = undefined;
    }
  }

  watch(isLocked, (locked) => (locked ? void load() : stop()), { immediate: true });
  onBeforeUnmount(stop);
  return background;
}
