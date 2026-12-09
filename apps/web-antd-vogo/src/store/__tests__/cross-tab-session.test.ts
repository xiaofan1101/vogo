import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const KEY = 'vogo-test-core-access';

const store = vi.hoisted(() => ({
  $hydrate() {
    const saved = JSON.parse(localStorage.getItem('vogo-test-core-access') ?? '{}');
    this.accessToken = saved.accessToken ?? null;
    this.isLockScreen = saved.isLockScreen ?? false;
  },
  accessToken: null as null | string,
  isLockScreen: false,
}));

vi.mock('@vben/stores', () => ({ useAccessStore: () => store }));

const { syncAccessAcrossTabs } = await import('#/store/cross-tab-session');

function otherTabWrites(value: null | Record<string, unknown>, key: null | string = KEY) {
  const newValue = value === null ? null : JSON.stringify(value);
  if (key !== null) {
    if (newValue === null) localStorage.removeItem(key);
    else localStorage.setItem(key, newValue);
  }
  window.dispatchEvent(new StorageEvent('storage', { key, newValue, storageArea: localStorage }));
}

describe('cross-tab admin session', () => {
  let reload: ReturnType<typeof vi.fn<() => void>>;
  let stop: () => void;

  beforeEach(() => {
    localStorage.clear();
    Object.assign(store, { accessToken: 'token-a', isLockScreen: false });
    reload = vi.fn<() => void>();
    stop = syncAccessAcrossTabs('vogo-test', reload);
  });
  afterEach(() => stop());

  it('reloads when another tab signs out', () => {
    otherTabWrites({ accessToken: null, isLockScreen: false });
    expect(reload).toHaveBeenCalledOnce();
  });

  it('reloads when another tab signs in as a different account', () => {
    otherTabWrites({ accessToken: 'token-b', isLockScreen: false });
    expect(reload).toHaveBeenCalledOnce();
  });

  it('reloads when another tab removes the saved session or clears storage', () => {
    otherTabWrites(null);
    otherTabWrites(null, null);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it('follows a lock from another tab without reloading the page', () => {
    otherTabWrites({ accessToken: 'token-a', isLockScreen: true });
    expect(store.isLockScreen).toBe(true);
    expect(reload).not.toHaveBeenCalled();
  });

  it('ignores unrelated storage keys', () => {
    otherTabWrites({ accessToken: 'token-b' }, 'other-key');
    expect(reload).not.toHaveBeenCalled();
    expect(store.accessToken).toBe('token-a');
  });
});
