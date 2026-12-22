import { afterEach, describe, expect, it, vi } from 'vitest';

import { DEVICE_ID_KEY, getDeviceId } from './device-id';

const DEVICE_ID_FORMAT = /^[\w-]{32}$/;

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('device id', () => {
  it('creates a random id the first time and reuses it afterwards', () => {
    const first = getDeviceId();

    expect(first).toMatch(DEVICE_ID_FORMAT);
    expect(localStorage.getItem(DEVICE_ID_KEY)).toBe(first);
    expect(getDeviceId()).toBe(first);
  });

  it('gives each browser its own id', () => {
    const first = getDeviceId();
    localStorage.clear();

    expect(getDeviceId()).not.toBe(first);
  });

  it('replaces a saved id the server would ignore', () => {
    localStorage.setItem(DEVICE_ID_KEY, 'not a device id!');

    const id = getDeviceId();

    expect(id).toMatch(DEVICE_ID_FORMAT);
    expect(localStorage.getItem(DEVICE_ID_KEY)).toBe(id);
  });

  it('gives no id instead of failing when storage cannot be read', () => {
    vi.stubGlobal('localStorage', {
      getItem: () => {
        throw new DOMException('storage disabled', 'SecurityError');
      },
    });

    expect(getDeviceId()).toBeUndefined();
  });

  it('gives no id instead of failing when storage cannot be written', () => {
    vi.stubGlobal('localStorage', {
      getItem: () => null,
      setItem: () => {
        throw new DOMException('quota exceeded', 'QuotaExceededError');
      },
    });

    expect(getDeviceId()).toBeUndefined();
  });
});
