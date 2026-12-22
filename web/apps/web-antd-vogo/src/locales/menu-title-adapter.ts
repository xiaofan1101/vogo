import type { LocaleAdapter } from '@vben/locales';

import type { MenuTitleSource } from '#/router/menu-titles';

/**
 * 内置菜单标题由后端按请求语言返回，切换语言时按新语言重新取，和其他语言资源一起生效：
 * 侧边栏、页签、面包屑、页面标题在同一次切换里换成新语言；取不到时菜单标题保持原样，不影响切换；
 * 切换失败整体回滚时恢复原来的标题。还没登记菜单来源（路由还没建好）时什么都不做。
 */
export function createMenuTitleAdapter(
  getSource: () => MenuTitleSource | undefined,
): LocaleAdapter<null> {
  return {
    async prepare(_load, lang) {
      const source = getSource();
      const next = (await source?.load(lang)) ?? null;
      return () => {
        if (!source || !next) return { apply() {}, restore() {} };
        const previous = source.snapshot(next.keys());
        return { apply: () => source.apply(next), restore: () => source.apply(previous) };
      };
    },
  };
}
