/** 系统时区下拉框的一项：value 是 IANA 时区名，label 带上 UTC 偏移。 */
export interface TimezoneOption {
  label: string;
  value: string;
}

// 浏览器的时区列表不含 UTC，服务端可以识别，单独补上。
const EXTRA_TIMEZONES = ['UTC'];
const OFFSET_PATTERN = /^GMT(?:([+-])(\d{2}):(\d{2}))?$/;

/** 时区在给定时刻相对 UTC 的偏移分钟数；浏览器不认识这个时区时返回 undefined。 */
function offsetMinutes(timeZone: string, at: Date): number | undefined {
  try {
    const name = new Intl.DateTimeFormat('en-US', { timeZone, timeZoneName: 'longOffset' })
      .formatToParts(at)
      .find((part) => part.type === 'timeZoneName')?.value;
    const match = OFFSET_PATTERN.exec(name ?? '');
    if (!match) return undefined;
    if (!match[1]) return 0;
    const minutes = Number(match[2]) * 60 + Number(match[3]);
    return match[1] === '-' ? -minutes : minutes;
  } catch {
    return undefined;
  }
}

function formatOffset(minutes: number): string {
  const sign = minutes < 0 ? '-' : '+';
  const hours = String(Math.floor(Math.abs(minutes) / 60)).padStart(2, '0');
  const rest = String(Math.abs(minutes) % 60).padStart(2, '0');
  return `UTC${sign}${hours}:${rest}`;
}

function toOption(value: string, at: Date): TimezoneOption & { offset: number | undefined } {
  const offset = offsetMinutes(value, at);
  const label = offset === undefined ? value : `(${formatOffset(offset)}) ${value}`;
  return { label, offset, value };
}

/**
 * 浏览器支持的全部 IANA 时区，标签带给定时刻的 UTC 偏移（夏令时期间与冬季不同），
 * 按偏移、再按名称排序；浏览器算不出偏移的排在最后。
 */
export function timezoneOptions(at: Date = new Date()): TimezoneOption[] {
  const names = new Set([...Intl.supportedValuesOf('timeZone'), ...EXTRA_TIMEZONES]);
  return [...names]
    .map((name) => toOption(name, at))
    .toSorted(
      (a, b) =>
        (a.offset ?? Number.POSITIVE_INFINITY) - (b.offset ?? Number.POSITIVE_INFINITY) ||
        a.value.localeCompare(b.value),
    )
    .map(({ label, value }) => ({ label, value }));
}

/** 浏览器能否按这个 IANA 时区名计算时间；不认识的名字（拼错、已废弃）返回 false。 */
export function isSupportedTimezone(value: string): boolean {
  if (!value) return false;
  try {
    // 不认识的时区名在构造时抛 RangeError。
    return Boolean(
      new Intl.DateTimeFormat('en-US', { timeZone: value }).resolvedOptions().timeZone,
    );
  } catch {
    return false;
  }
}

/** 已保存的时区不在列表里（如旧别名）时补到末尾，避免下拉框只显示空白；在列表里时原样返回。 */
export function withTimezone(
  options: TimezoneOption[],
  value: string,
  at: Date = new Date(),
): TimezoneOption[] {
  if (!value || options.some((option) => option.value === value)) return options;
  const { label } = toOption(value, at);
  return [...options, { label, value }];
}

/** 下拉框搜索：按时区名或偏移（如 shanghai、+08）匹配，不区分大小写。 */
export function matchesTimezone(input: string, option?: TimezoneOption): boolean {
  return option?.label.toLowerCase().includes(input.trim().toLowerCase()) ?? false;
}
