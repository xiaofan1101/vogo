/**
 * 生成随机的 UUID（第 4 版），用作请求编号、幂等键。
 * crypto.randomUUID 只在安全上下文（HTTPS 或 localhost）里有，内网用 HTTP 部署时它是 undefined，
 * 这时退回 crypto.getRandomValues（不要求安全上下文）自己拼出同样格式的 UUID。
 */
export function randomUUID(): string {
  if (typeof globalThis.crypto.randomUUID === 'function') return globalThis.crypto.randomUUID();
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16));
  // 第 7 个字节的高 4 位是版本号 4，第 9 个字节的高 2 位是变体 10（RFC 9562）。
  bytes[6] = ((bytes[6] ?? 0) & 0x0f) | 0x40;
  bytes[8] = ((bytes[8] ?? 0) & 0x3f) | 0x80;
  const hex = [...bytes].map((value) => value.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
