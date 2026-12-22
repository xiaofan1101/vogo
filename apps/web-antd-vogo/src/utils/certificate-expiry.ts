const DAY_MS = 24 * 60 * 60 * 1000;

/** 剩余天数不超过这个数就标出来，和每日到期提醒第一次发出的时间一致。 */
const CERTIFICATE_EXPIRY_WARNING_DAYS = 30;

/** 证书剩余的整天数（不足一天算一天），已过期为 0；还早或没有到期时间时返回 undefined。 */
export function certificateDaysLeft(notAfter?: string, now = Date.now()): number | undefined {
  const expiresAt = Date.parse(notAfter ?? '');
  if (Number.isNaN(expiresAt)) return undefined;
  const days = Math.max(0, Math.ceil((expiresAt - now) / DAY_MS));
  return days > CERTIFICATE_EXPIRY_WARNING_DAYS ? undefined : days;
}
