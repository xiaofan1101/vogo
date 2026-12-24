import type { ArticleItem, HomeSeo, SiteConfig } from '../api';
import type { SectionMap } from './content';
import type { SiteTemplate } from './templates';

import { reactive, readonly } from 'vue';

import { getHomeDataApi } from '../api';
import { siteFavicon } from './brand';
import { toSectionMap } from './content';
import { resolveBrandColor, resolveTemplate } from './templates';

export interface SiteState {
  articles: ArticleItem[];
  brandColor: string;
  error: string;
  hasDocs: boolean;
  loaded: boolean;
  loading: boolean;
  sections: SectionMap;
  seo?: HomeSeo;
  site?: SiteConfig;
  template: SiteTemplate;
}

const state = reactive<SiteState>({
  articles: [],
  brandColor: resolveBrandColor('', 'clean'),
  error: '',
  hasDocs: false,
  loaded: false,
  loading: false,
  sections: {},
  template: 'clean',
});

let pending: Promise<void> | undefined;

function siteName(site?: SiteConfig): string {
  return site?.systemName || site?.name || '';
}

function applyFavicon(favicon: string): void {
  if (!favicon) return;
  let link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
  if (!link) {
    link = document.createElement('link');
    link.rel = 'icon';
    document.head.append(link);
  }
  link.setAttribute('href', favicon);
}

async function fetchSite(): Promise<void> {
  state.loading = true;
  state.error = '';
  try {
    const home = await getHomeDataApi();
    const template = resolveTemplate(
      home.site.template,
      new URLSearchParams(location.search).get('template'),
    );
    Object.assign(state, {
      articles: home.articles,
      brandColor: resolveBrandColor(home.site.primaryColor, template),
      // 首页接口直接告诉有没有公开文档，不为此取文档目录。
      hasDocs: home.hasDocs,
      loaded: true,
      sections: toSectionMap(home.blocks),
      seo: home.seo,
      site: home.site,
      template,
    });
    // 页面标题和描述由各页面按 site/page-meta 设置，这里只设置标签图标。
    applyFavicon(siteFavicon(home.site));
  } catch (error: unknown) {
    state.error = error instanceof Error ? error.message : String(error);
  } finally {
    state.loading = false;
  }
}

/** 站点数据为模块级单例，所有页面共享同一次加载。 */
export function useSite() {
  return {
    load(): Promise<void> {
      pending ??= fetchSite();
      return pending;
    },
    siteName: () => siteName(state.site),
    state: readonly(state),
  };
}
