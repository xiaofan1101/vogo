import type { DeepReadonly } from 'vue';

import type { SiteState } from './use-site';

import { watchEffect } from 'vue';

import { copy } from '../copy';
import { useSite } from './use-site';

/** 写入文档头部的页面元信息。 */
export interface PageMeta {
  description?: string;
  /** 不允许搜索引擎收录：404 视图设置。 */
  noindex?: boolean;
  title: string;
}

/** 页面自己的元信息：name 是页面名（标题里排在站点名前），description 为空时使用站点描述。 */
export interface SitePageInput {
  description?: string;
  name: string;
  noindex?: boolean;
}

/** 站点级信息，来自租户公开配置和首页内容。 */
export interface SiteMetaSource {
  /** 站点描述：后台“首页 SEO”的页面描述。 */
  description: string;
  /** 首页标题：后台“首页 SEO”的页面标题，留空时使用站点名称。 */
  homeTitle: string;
  name: string;
  /** 标语：首屏的副标题。 */
  slogan: string;
}

const TITLE_SEPARATOR = ' - ';

/** 按顺序拼出标题，跳过空白项。 */
export function joinTitle(...parts: (string | undefined)[]): string {
  return parts
    .map((part) => part?.trim() ?? '')
    .filter(Boolean)
    .join(TITLE_SEPARATOR);
}

/** 从站点状态取出标题和描述需要的站点信息；name 是站点名称（useSite().siteName()，与页头显示的一致）。 */
export function siteMetaSource(state: DeepReadonly<SiteState>, name: string): SiteMetaSource {
  return {
    description: state.page?.seoDescription?.trim() ?? '',
    homeTitle: state.page?.seoTitle?.trim() ?? '',
    name,
    slogan: state.sections.hero?.subtitle?.trim() ?? '',
  };
}

/** 首页：设置了首页标题时原样使用；否则是站点名称，有标语或站点描述时一并带上。 */
export function homePageMeta(site: SiteMetaSource): PageMeta {
  return {
    description: site.description || site.slogan,
    title: site.homeTitle || joinTitle(site.name, site.slogan || site.description),
  };
}

/** 其他页面：标题是“页面名 - 站点名称”，描述缺省时使用站点描述，再缺省时使用标语。 */
export function sitePageMeta(page: SitePageInput, site: SiteMetaSource): PageMeta {
  return {
    description: page.description?.trim() || site.description || site.slogan,
    noindex: page.noindex,
    title: joinTitle(page.name, site.name),
  };
}

/** 404 视图的页面元信息：不允许收录。 */
export function notFoundPage(): SitePageInput {
  return { name: copy.notFound, noindex: true };
}

function setNamedMeta(name: string, content: string | undefined): void {
  let meta = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
  if (!content) {
    meta?.remove();
    return;
  }
  if (!meta) {
    meta = document.createElement('meta');
    meta.name = name;
    document.head.append(meta);
  }
  meta.content = content;
}

/** 写入 document.title、meta description 和 robots。标题为空时保留原标题；描述为空、不是 404 时移除对应标签。 */
export function applyPageMeta(meta: PageMeta): void {
  if (meta.title) document.title = meta.title;
  setNamedMeta('description', meta.description?.trim());
  setNamedMeta('robots', meta.noindex ? 'noindex' : undefined);
}

/** 页面组件内使用：页面数据或站点信息变化时更新元信息。每个路由页面都调用一次，切换页面时覆盖上一页的设置。 */
export function usePageMeta(page: () => 'home' | SitePageInput): void {
  const site = useSite();
  watchEffect(() => {
    const input = page();
    const source = siteMetaSource(site.state, site.siteName());
    applyPageMeta(input === 'home' ? homePageMeta(source) : sitePageMeta(input, source));
  });
}
