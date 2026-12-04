/** 设备标识在浏览器本地存储的键。 */
export const DEVICE_ID_STORAGE_KEY = 'vogo.deviceId';

const DEVICE_ID_PATTERN = /^[\w-]{16,64}$/;
const DEVICE_ID_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-';
const DEVICE_ID_LENGTH = 32;

function randomDeviceId(): string {
  const bytes = new Uint8Array(DEVICE_ID_LENGTH);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (byte) => DEVICE_ID_ALPHABET[byte % DEVICE_ID_ALPHABET.length]).join('');
}

/**
 * 返回本浏览器的设备标识，随请求以 X-Device-Id 发给后端，用于识别新设备登录。第一次需要时生成随机串并保存，
 * 之后一直复用；浏览器禁用本地存储时返回空串（请求不带这个头，后端不判断新设备）。
 */
export function getDeviceId(): string {
  try {
    const stored = localStorage.getItem(DEVICE_ID_STORAGE_KEY);
    if (stored && DEVICE_ID_PATTERN.test(stored)) return stored;
    const created = randomDeviceId();
    localStorage.setItem(DEVICE_ID_STORAGE_KEY, created);
    return created;
  } catch {
    return '';
  }
}
