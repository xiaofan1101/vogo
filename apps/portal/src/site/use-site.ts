import type { ArticleItem, PageItem, SiteConfig } from '../api';
import type { SectionMap } from './content';
import type { SiteTemplate } from './templates';

import { reactive, readonly } from 'vue';

import { getDocumentTreeApi, getHomeDataApi } from '../api';
import { toSectionMap } from './content';
import { resolveBrandColor, resolveTemplate } from './templates';

export interface SiteState {
  articles: ArticleItem[];
  brandColor: string;
  error: string;
  hasDocs: boolean;
  loaded: boolean;
  loading: boolean;
  page?: PageItem;
  sections: SectionMap;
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

function applyFavicon(favicon: string | undefined): void {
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
    const [home, docs] = await Promise.all([
      getHomeDataApi(),
      getDocumentTreeApi().catch(() => undefined),
    ]);
    const template = resolveTemplate(
      home.site.template,
      new URLSearchParams(location.search).get('template'),
    );
    Object.assign(state, {
      articles: home.articles,
      brandColor: resolveBrandColor(home.site.primaryColor, template),
      hasDocs: (docs?.documents.length ?? 0) > 0,
      loaded: true,
      page: home.page?.id ? home.page : undefined,
      sections: toSectionMap(home.blocks),
      site: home.site,
      template,
    });
    // 页面标题和描述由各页面按 site/page-meta 设置，这里只设置标签图标。
    applyFavicon(home.site.favicon);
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
