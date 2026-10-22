const SEPARATORS = ['，', '、', ','];

/** 按第一个逗号或顿号把标题拆成“前缀 + 强调段”；没有分隔符时整句作为强调段。 */
export function splitEmphasis(title: string): [lead: string, emphasis: string] {
  const index = Math.min(
    ...SEPARATORS.map((separator) => title.indexOf(separator)).filter((value) => value > 0),
  );
  if (!Number.isFinite(index) || index >= title.length - 1) return ['', title];
  return [title.slice(0, index + 1), title.slice(index + 1)];
}
