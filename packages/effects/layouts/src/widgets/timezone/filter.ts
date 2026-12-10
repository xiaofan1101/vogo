/** 时区弹窗里的一项：value 是 IANA 时区名，label 是显示文字（通常带 UTC 偏移）。 */
export interface TimezoneChoice {
  label: string;
  value: string;
}

/** 按关键字筛选时区：显示文字或时区名包含关键字即匹配，不区分大小写；关键字为空时全部保留。 */
export function filterTimezoneOptions<T extends TimezoneChoice>(
  options: T[],
  keyword: string,
): T[] {
  const needle = keyword.trim().toLowerCase();
  if (!needle) return options;
  return options.filter(
    (option) =>
      option.label.toLowerCase().includes(needle) ||
      option.value.toLowerCase().includes(needle),
  );
}
