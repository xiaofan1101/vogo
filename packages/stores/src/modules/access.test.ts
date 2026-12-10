import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useAccessStore } from './access';

describe('useAccessStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('updates accessMenus state', () => {
    const store = useAccessStore();
    expect(store.accessMenus).toEqual([]);
    store.setAccessMenus([{ name: 'Dashboard', path: '/dashboard' }]);
    expect(store.accessMenus).toEqual([
      { name: 'Dashboard', path: '/dashboard' },
    ]);
  });

  it('updates accessToken state correctly', () => {
    const store = useAccessStore();
    expect(store.accessToken).toBeNull(); // 初始状态
    store.setAccessToken('abc123');
    expect(store.accessToken).toBe('abc123');
  });

  it('returns the correct accessToken', () => {
    const store = useAccessStore();
    store.setAccessToken('xyz789');
    expect(store.accessToken).toBe('xyz789');
  });

  it('locks the screen without keeping any password in the store', () => {
    const store = useAccessStore();
    store.lockScreen();
    expect(store.isLockScreen).toBe(true);
    expect(Object.keys(store.$state).join(',')).not.toMatch(/password/i);
    store.unlockScreen();
    expect(store.isLockScreen).toBe(false);
  });

  it('records when the screen was locked and clears it on unlock', () => {
    vi.useFakeTimers();
    try {
      vi.setSystemTime(new Date('2026-12-01T23:10:00'));
      const store = useAccessStore();
      expect(store.lockedAt).toBeNull();

      store.lockScreen();
      expect(store.lockedAt).toBe(new Date('2026-12-01T23:10:00').getTime());

      store.unlockScreen();
      expect(store.lockedAt).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  // 测试设置空的访问菜单列表
  it('handles empty accessMenus correctly', () => {
    const store = useAccessStore();
    store.setAccessMenus([]);
    expect(store.accessMenus).toEqual([]);
  });

  // 测试设置空的访问路由列表
  it('handles empty accessRoutes correctly', () => {
    const store = useAccessStore();
    store.setAccessRoutes([]);
    expect(store.accessRoutes).toEqual([]);
  });
});
