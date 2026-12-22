import type { BlockItem, MemberMenuItem } from '../api';
import type { FooterColumn, FooterExtra, HeroExtra, SiteAction, SiteSectionCode } from './types';

import { copy, interpolate } from '../copy';

export type SectionMap = Partial<Record<SiteSectionCode, BlockItem>>;

export interface HeroView {
  badge: string;
  highlights: string[];
  image: string;
  primaryAction: SiteAction;
  secondaryAction: SiteAction;
  subtitle: string;
  title: string;
}

export interface FooterView {
  columns: FooterColumn[];
  copyright: string;
  icp: string;
  serviceEmail: string;
  servicePhone: string;
  summary: string;
}

/** 系统参数里的页脚信息；版权所有方为空时使用站点名称。 */
export interface FooterSettings {
  copyrightOwner: string;
  icp: string;
  serviceEmail: string;
  servicePhone: string;
  siteName: string;
}

export interface NavItem {
  external?: boolean;
  key: string;
  label: string;
  to: string;
}

export interface NavInput {
  adminEntry: boolean;
  developerPortal: boolean;
  hasArticles: boolean;
  hasDocs: boolean;
  memberMenus: MemberMenuItem[];
  sections: SectionMap;
}

/** 服务端只返回应展示的板块，这里按 code 建索引。 */
export function toSectionMap(blocks: BlockItem[]): SectionMap {
  return Object.fromEntries(blocks.map((block) => [block.code, block])) as SectionMap;
}

/** 读取板块的结构化字段；服务端已校验结构，调用方按板块断言具体类型。 */
export function sectionExtra(block: BlockItem | undefined): unknown {
  return block?.extra ?? {};
}

function hasAction(action: SiteAction | undefined): action is SiteAction {
  return Boolean(action?.text && action.url);
}

/** 首屏始终渲染：缺失的标题、简介和按钮使用站点名称与界面文案兜底。 */
export function heroView(block: BlockItem | undefined, siteName: string): HeroView {
  const extra = sectionExtra(block) as HeroExtra;
  return {
    badge: extra.badge ?? '',
    highlights: extra.highlights ?? [],
    image: block?.image ?? '',
    primaryAction: hasAction(extra.primaryAction)
      ? extra.primaryAction
      : { text: copy.registerMember, url: '/member' },
    secondaryAction: hasAction(extra.secondaryAction)
      ? extra.secondaryAction
      : { text: copy.memberLogin, url: '/member' },
    subtitle: block?.subtitle || interpolate(copy.heroWelcome, { name: siteName }),
    title: block?.title || siteName,
  };
}

/** 页脚始终渲染版权行，其余内容来自页脚板块。 */
export function footerView(
  block: BlockItem | undefined,
  settings: FooterSettings,
  year: number,
): FooterView {
  const extra = sectionExtra(block) as FooterExtra;
  return {
    columns: extra.columns ?? [],
    copyright: `© ${year} ${settings.copyrightOwner || settings.siteName}`,
    icp: settings.icp,
    serviceEmail: settings.serviceEmail,
    servicePhone: settings.servicePhone,
    summary: block?.content ?? '',
  };
}

/** 导航只指向有内容的板块与页面。 */
export function navItems(input: NavInput): NavItem[] {
  const anchors: [SiteSectionCode, string][] = [
    ['features', copy.navFeatures],
    ['pricing', copy.navPricing],
    ['cases', copy.navCases],
  ];
  const items: NavItem[] = [{ key: 'home', label: copy.navHome, to: '/' }];
  for (const [code, label] of anchors) {
    if (input.sections[code]) items.push({ key: code, label, to: `/#${code}` });
  }
  if (input.hasArticles) items.push({ key: 'news', label: copy.navNews, to: '/news' });
  if (input.hasDocs) items.push({ key: 'docs', label: copy.navDocs, to: '/docs' });
  if (input.developerPortal) {
    items.push({ key: 'developers', label: copy.navDevelopers, to: '/developers' });
  }
  for (const menu of input.memberMenus) {
    items.push({
      external: menu.external,
      key: `menu-${menu.id}`,
      label: menu.name,
      to: menu.path,
    });
  }
  items.push({ key: 'member', label: copy.navMember, to: '/member' });
  if (input.adminEntry) items.push({ key: 'admin', label: copy.admin, to: '/admin/' });
  return items;
}
