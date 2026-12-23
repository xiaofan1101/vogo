/** 使用率到多少标黄、标红，只是颜色，不触发告警。 */
const WARNING_PERCENT = 80;
const CRITICAL_PERCENT = 90;

/** 使用率的提示颜色；还不高时返回 undefined，用默认颜色。 */
export function usageColor(percent: null | number | undefined): string | undefined {
  if (percent === null || percent === undefined) return undefined;
  if (percent >= CRITICAL_PERCENT) return '#ff4d4f';
  if (percent >= WARNING_PERCENT) return '#faad14';
  return undefined;
}
