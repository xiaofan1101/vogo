import { effectScope, nextTick, ref } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  allowedAutoLockMinutes,
  autoLockDurationLabel,
  LAST_ACTIVITY_STORAGE_KEY,
  useAutoLock,
} from '#/layouts/auto-lock';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}${JSON.stringify(params)}` : key,
}));

const MINUTE = 60_000;

function memoryStorage() {
  const values = new Map<string, string>();
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
  };
}

function setup(minutes: number) {
  const lockedRef = ref(false);
  const lock = vi.fn(() => {
    lockedRef.value = true;
  });
  const storage = memoryStorage();
  const minutesRef = ref(minutes);
  const scope = effectScope();
  scope.run(() =>
    useAutoLock({ isLocked: () => lockedRef.value, lock, minutes: minutesRef, storage }),
  );
  return { lock, lockedRef, minutesRef, scope, storage };
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-12-03T09:00:00Z'));
});

afterEach(() => {
  vi.useRealTimers();
});

describe('auto lock', () => {
  it('locks after the configured idle time and restarts the clock after unlocking', async () => {
    const { lock, lockedRef, scope } = setup(5);

    vi.advanceTimersByTime(4 * MINUTE);
    window.dispatchEvent(new Event('keydown'));
    vi.advanceTimersByTime(4 * MINUTE);
    expect(lock).not.toHaveBeenCalled();

    vi.advanceTimersByTime(MINUTE + 10_000);
    expect(lock).toHaveBeenCalledTimes(1);
    await nextTick();

    vi.advanceTimersByTime(10 * MINUTE);
    lockedRef.value = false;
    await nextTick();
    vi.advanceTimersByTime(4 * MINUTE);
    expect(lock).toHaveBeenCalledTimes(1);
    scope.stop();
  });

  it('counts activity from other tabs of the same browser', () => {
    const { lock, scope, storage } = setup(5);

    vi.advanceTimersByTime(4 * MINUTE);
    storage.setItem(LAST_ACTIVITY_STORAGE_KEY, String(Date.now()));
    vi.advanceTimersByTime(4 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
    vi.advanceTimersByTime(MINUTE + 10_000);
    expect(lock).toHaveBeenCalledTimes(1);
    scope.stop();
  });

  it('does nothing while auto lock is off and stops when the layout is gone', async () => {
    const { lock, minutesRef, scope } = setup(0);

    vi.advanceTimersByTime(120 * MINUTE);
    expect(lock).not.toHaveBeenCalled();

    minutesRef.value = 5;
    await nextTick();
    scope.stop();
    vi.advanceTimersByTime(120 * MINUTE);
    expect(lock).not.toHaveBeenCalled();
  });

  it('only offers times within the administrator limit', () => {
    expect(allowedAutoLockMinutes(0)).toEqual([0, 5, 10, 15, 30, 60, 120, 180, 240, 300, 480]);
    expect(allowedAutoLockMinutes(15)).toEqual([5, 10, 15]);
    expect(allowedAutoLockMinutes(240)).toEqual([5, 10, 15, 30, 60, 120, 180, 240]);
  });

  it('shows whole hours from two hours up and shorter times in minutes', () => {
    expect(autoLockDurationLabel(60)).toBe('system.texts.lockScreenDurationMinutes{"value":60}');
    expect(autoLockDurationLabel(120)).toBe('system.texts.lockScreenDurationHours{"value":2}');
    expect(autoLockDurationLabel(480)).toBe('system.texts.lockScreenDurationHours{"value":8}');
  });
});
