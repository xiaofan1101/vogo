/** 一组对齐的滚动位置：原文滚到 source 时，预览滚到 preview。 */
export interface ScrollAnchor {
  preview: number;
  source: number;
}

// 与 renderSafeMarkdown 拆行的规则一致：\r\n、\r、\n 和 Unicode 行、段分隔符都算换行。
const LINE_BREAK = /\r\n?|\n|[\u2028\u2029]/g;

/** 原文每一行（从 0 数）在文本里的起始位置。 */
export function lineStartOffsets(text: string): number[] {
  const offsets = [0];
  for (const match of text.matchAll(LINE_BREAK)) {
    offsets.push(match.index + match[0].length);
  }
  return offsets;
}

/**
 * 把各块内容在两边的滚动位置整理成锚点：首尾分别是两边的顶部和底部，中间只保留两边都往下走的块。
 * 原文滚到底也到不了顶的最后几块不单独对齐，交给底部锚点。
 */
export function buildScrollAnchors(
  pairs: ScrollAnchor[],
  sourceMax: number,
  previewMax: number,
): ScrollAnchor[] {
  const anchors: ScrollAnchor[] = [{ preview: 0, source: 0 }];
  for (const pair of pairs) {
    const last = anchors.at(-1)!;
    const preview = Math.min(pair.preview, previewMax);
    if (
      Number.isFinite(pair.source) &&
      pair.source > last.source &&
      pair.source < sourceMax &&
      preview >= last.preview
    ) {
      anchors.push({ preview, source: pair.source });
    }
  }
  if (sourceMax > anchors.at(-1)!.source) {
    anchors.push({ preview: Math.max(previewMax, anchors.at(-1)!.preview), source: sourceMax });
  }
  return anchors;
}

/** 原文滚到 source 时预览应滚到的位置：落在两个锚点之间时按比例取中间值。 */
export function interpolateScroll(anchors: ScrollAnchor[], source: number): number {
  if (anchors.length < 2) return 0;
  const last = anchors.at(-1)!;
  if (source >= last.source) return last.preview;
  for (let index = 1; index < anchors.length; index += 1) {
    const end = anchors[index]!;
    if (source <= end.source) {
      const start = anchors[index - 1]!;
      if (source <= start.source) return start.preview;
      const ratio = (source - start.source) / (end.source - start.source);
      return start.preview + ratio * (end.preview - start.preview);
    }
  }
  return last.preview;
}
