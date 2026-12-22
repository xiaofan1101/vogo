import type { Ref } from 'vue';

import { onScopeDispose, ref, watch } from 'vue';

import { $t } from '#/locales';

/** 自动锁屏可选的分钟数，与后端配置项 lockScreen.autoLockMinutes 的选项一致；0 表示不自动锁屏。 */
export const AUTO_LOCK_MINUTES_OPTIONS = [0, 5, 10, 15, 30, 60, 120, 180, 240, 300, 480] as const;

/** 当前用户生效的自动锁屏分钟数：进入后台时读取，个人中心保存后更新。 */
export const autoLockMinutes = ref(0);

/** 同一浏览器各标签页共享最近一次操作时间的存储键：在任一标签页操作，其他标签页也不会锁屏。 */
export const LAST_ACTIVITY_STORAGE_KEY = 'vogo-last-activity-at';

/** 每 10 秒检查一次是否到时间：锁屏最多比设定时间晚 10 秒。 */
const CHECK_INTERVAL_MS = 10_000;
/** 最近操作时间最多每 5 秒写一次存储，避免鼠标移动时频繁写入。 */
const SHARE_INTERVAL_MS = 5000;
const MS_PER_MINUTE = 60_000;
const MINUTES_PER_HOUR = 60;
/** 从 2 小时起按小时显示：60 分钟仍写分钟，英文也不用处理 1 hour 的单数。 */
const MIN_HOURS_SHOWN_IN_HOURS = 2;
const ACTIVITY_EVENTS = ['keydown', 'pointerdown', 'pointermove', 'scroll', 'touchstart', 'wheel'];

/** 自动锁屏时长的文字：2 小时及以上的整小时写成小时（如 480 写成 8 小时），更短的写成分钟；与后端提示的写法一致。 */
export function autoLockDurationLabel(minutes: number): string {
  const hours = minutes / MINUTES_PER_HOUR;
  return Number.isInteger(hours) && hours >= MIN_HOURS_SHOWN_IN_HOURS
    ? $t('system.texts.lockScreenDurationHours', { value: hours })
    : $t('system.texts.lockScreenDurationMinutes', { value: minutes });
}

export function autoLockMinutesLabel(minutes: number): string {
  return minutes > 0
    ? $t('system.texts.lockScreenAutoLockAfter', { duration: autoLockDurationLabel(minutes) })
    : $t('system.texts.lockScreenAutoLockOff');
}

/** 个人可选的分钟数：管理员设了时间时只能选不超过它的时间，不能关闭；管理员不自动锁屏时可以任选。 */
export function allowedAutoLockMinutes(tenantMinutes: number): number[] {
  return AUTO_LOCK_MINUTES_OPTIONS.filter(
    (minutes) => tenantMinutes === 0 || (minutes > 0 && minutes <= tenantMinutes),
  );
}

export interface AutoLockOptions {
  /** 无操作多少分钟后锁屏，0 表示不自动锁屏。 */
  minutes: Ref<number>;
  isLocked: () => boolean;
  lock: () => void;
  now?: () => number;
  storage?: Pick<Storage, 'getItem' | 'setItem'>;
}

/**
 * 超过设定时间没有键盘、鼠标、触摸或滚动操作就锁屏。
 * 锁屏期间的操作不计入；解锁后重新计时。
 */
export function useAutoLock(options: AutoLockOptions): void {
  const now = options.now ?? Date.now;
  const storage = options.storage ?? globalThis.localStorage;
  let lastActivity = now();
  let lastShared = 0;
  let timer: ReturnType<typeof setInterval> | undefined;

  function share(at: number) {
    lastShared = at;
    try {
      storage.setItem(LAST_ACTIVITY_STORAGE_KEY, String(at));
    } catch {
      // 存储不可用（如隐私模式）时只按本标签页的操作计时。
    }
  }

  function sharedActivity(): number {
    try {
      return Number(storage.getItem(LAST_ACTIVITY_STORAGE_KEY)) || 0;
    } catch {
      return 0;
    }
  }

  function recordActivity() {
    if (options.isLocked()) return;
    lastActivity = now();
    if (lastActivity - lastShared >= SHARE_INTERVAL_MS) share(lastActivity);
  }

  function check() {
    const minutes = options.minutes.value;
    if (minutes <= 0 || options.isLocked()) return;
    const latest = Math.max(lastActivity, sharedActivity());
    if (now() - latest >= minutes * MS_PER_MINUTE) options.lock();
  }

  // 电脑休眠或标签页在后台时计时器会被推迟，回到页面时立即检查一次。
  function checkWhenVisible() {
    if (document.visibilityState === 'visible') check();
  }

  function stop() {
    if (timer === undefined) return;
    clearInterval(timer);
    timer = undefined;
    for (const event of ACTIVITY_EVENTS) window.removeEventListener(event, recordActivity, true);
    document.removeEventListener('visibilitychange', checkWhenVisible);
  }

  function start() {
    lastActivity = now();
    share(lastActivity);
    timer = setInterval(check, CHECK_INTERVAL_MS);
    for (const event of ACTIVITY_EVENTS) {
      window.addEventListener(event, recordActivity, { capture: true, passive: true });
    }
    document.addEventListener('visibilitychange', checkWhenVisible);
  }

  watch(
    options.minutes,
    (minutes) => {
      stop();
      if (minutes > 0) start();
    },
    { immediate: true },
  );
  watch(options.isLocked, (locked) => {
    if (!locked && timer !== undefined) {
      lastActivity = now();
      share(lastActivity);
    }
  });
  onScopeDispose(stop);
}
