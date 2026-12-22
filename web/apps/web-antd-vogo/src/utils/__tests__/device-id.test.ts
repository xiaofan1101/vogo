import { afterEach, describe, expect, it } from 'vitest';

import { DEVICE_ID_STORAGE_KEY, getDeviceId } from '../device-id';

afterEach(() => {
  localStorage.clear();
});

// 设备标识用于识别新设备登录：浏览器第一次需要时生成一个随机串，之后一直复用；格式与后端要求一致（16–64 位字母数字和 _-）。
describe('device id', () => {
  it('creates one random id and reuses it', () => {
    const first = getDeviceId();
    expect(first).toMatch(/^[\w-]{16,64}$/);
    expect(getDeviceId()).toBe(first);
    expect(localStorage.getItem(DEVICE_ID_STORAGE_KEY)).toBe(first);
  });

  it('replaces a stored value that does not look like an id', () => {
    localStorage.setItem(DEVICE_ID_STORAGE_KEY, 'bad value!');
    const id = getDeviceId();
    expect(id).toMatch(/^[\w-]{16,64}$/);
    expect(id).not.toBe('bad value!');
  });
});
