import { describe, expect, it } from 'vitest';

import {
  buildScrollAnchors,
  interpolateScroll,
  lineStartOffsets,
} from '../system/config/markdown-scroll-sync';

describe('markdown editor scroll sync', () => {
  it('finds where each source line starts, with the same line breaks as the renderer', () => {
    expect(lineStartOffsets('ab\ncd\r\ne\u2028f')).toEqual([0, 3, 7, 9]);
    expect(lineStartOffsets('')).toEqual([0]);
  });

  it('keeps anchors in order between the top and the bottom of both panes', () => {
    const anchors = buildScrollAnchors(
      [
        { preview: 0, source: 0 },
        { preview: 300, source: 100 },
        // 顺序倒退的块（例如原文还没渲染完）不当作锚点。
        { preview: 250, source: 150 },
        { preview: 600, source: 200 },
        // 原文到底也滚不到顶的最后几块交给底部锚点。
        { preview: 900, source: 450 },
      ],
      400,
      800,
    );

    expect(anchors).toEqual([
      { preview: 0, source: 0 },
      { preview: 300, source: 100 },
      { preview: 600, source: 200 },
      { preview: 800, source: 400 },
    ]);
  });

  it('scrolls the preview to the matching place between two anchors', () => {
    const anchors = [
      { preview: 0, source: 0 },
      { preview: 300, source: 100 },
      { preview: 800, source: 400 },
    ];

    expect(interpolateScroll(anchors, 50)).toBe(150);
    expect(interpolateScroll(anchors, 100)).toBe(300);
    expect(interpolateScroll(anchors, 250)).toBe(550);
    expect(interpolateScroll(anchors, 500)).toBe(800);
    expect(interpolateScroll(anchors, -10)).toBe(0);
    expect(interpolateScroll([{ preview: 0, source: 0 }], 30)).toBe(0);
  });
});
