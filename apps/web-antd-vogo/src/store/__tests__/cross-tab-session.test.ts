import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const KEY = 'vogo-test-core-access';

const store = vi.hoisted(() => ({
  $hydrate() {
    const saved = JSON.parse(localStorage.getItem('vogo-test-core-access') ?? '{}');
    this.isLockScreen = saved.isLockScreen ?? false;
  },
  browserSession: null as null | string,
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
    Object.assign(store, { browserSession: null, isLockScreen: false });
    reload = vi.fn<() => void>();
    stop = syncAccessAcrossTabs('vogo-test', reload);
  });
  afterEach(() => stop());

  it('reloads when another tab signs out', () => {
    otherTabWrites({ signedOut: true }, 'vogo:admin:session');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('reloads when another tab signs in as a different account', () => {
    otherTabWrites({ signedIn: true }, 'vogo:admin:session');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('reloads when another tab removes the saved session or clears storage', () => {
    otherTabWrites(null);
    otherTabWrites(null, null);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it('follows a lock from another tab without reloading the page', () => {
    otherTabWrites({ isLockScreen: true });
    expect(store.isLockScreen).toBe(true);
    expect(reload).not.toHaveBeenCalled();
  });

  it('ignores unrelated storage keys', () => {
    otherTabWrites({ signedIn: true }, 'vogo:member:session');
    expect(reload).not.toHaveBeenCalled();
  });
});
