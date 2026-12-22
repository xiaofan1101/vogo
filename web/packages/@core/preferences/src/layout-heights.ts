import type { Preferences } from './types';

interface LayoutHeights {
  footer: number;
  header: number;
  tabbar: number;
}

/** 紧凑模式下顶栏、标签栏、页脚的高度上限（px），配置的高度更低时用配置的高度。 */
const COMPACT_LAYOUT_HEIGHTS: Readonly<LayoutHeights> = {
  footer: 28,
  header: 40,
  tabbar: 32,
};

/** 布局实际使用的顶栏、标签栏、页脚高度。 */
function resolveLayoutHeights(
  preferences: Pick<Preferences, 'app' | 'footer' | 'header' | 'tabbar'>,
): LayoutHeights {
  const configured: LayoutHeights = {
    footer: preferences.footer.height,
    header: preferences.header.height,
    tabbar: preferences.tabbar.height,
  };
  if (!preferences.app.compact) return configured;
  return {
    footer: Math.min(configured.footer, COMPACT_LAYOUT_HEIGHTS.footer),
    header: Math.min(configured.header, COMPACT_LAYOUT_HEIGHTS.header),
    tabbar: Math.min(configured.tabbar, COMPACT_LAYOUT_HEIGHTS.tabbar),
  };
}

export type { LayoutHeights };

export { COMPACT_LAYOUT_HEIGHTS, resolveLayoutHeights };
