/** 设备标识的请求头：服务端只用它识别新设备登录，格式不对时当作没有。 */
export const DEVICE_ID_HEADER = 'X-Device-Id';
/** 设备标识在 localStorage 里的键名：浏览器第一次需要时生成，之后一直复用。 */
export const DEVICE_ID_KEY = 'vogo.deviceId';

const DEVICE_ID_LENGTH = 32;
/** 64 个字符，随机字节对 64 取余后每个字符出现的概率相同。 */
const DEVICE_ID_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';
/** 与服务端的校验一致：16–64 个 [A-Za-z0-9_-] 字符。 */
const DEVICE_ID_PATTERN = /^[\w-]{16,64}$/;

function newDeviceId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(DEVICE_ID_LENGTH));
  return Array.from(bytes, (byte) => DEVICE_ID_ALPHABET[byte % DEVICE_ID_ALPHABET.length]).join('');
}

/**
 * 返回本浏览器的设备标识：已保存且格式正确就复用，否则生成一个并保存。
 * localStorage 不可用（如禁用存储、写入失败）时返回 undefined，请求不带设备标识，不报错。
 */
export function getDeviceId(): string | undefined {
  try {
    const saved = localStorage.getItem(DEVICE_ID_KEY);
    if (saved && DEVICE_ID_PATTERN.test(saved)) return saved;
    const created = newDeviceId();
    localStorage.setItem(DEVICE_ID_KEY, created);
    return created;
  } catch {
    return undefined;
  }
}
