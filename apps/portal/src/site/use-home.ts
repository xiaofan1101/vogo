import type { ArticleItem } from '../api';
import type { HeroView, SectionMap } from './content';
import type {
  CaseItem,
  FeatureItem,
  PricingExtra,
  PricingPlan,
  PricingRow,
  ShowcaseItem,
  SiteAction,
} from './types';

import { computed } from 'vue';

import { heroView, sectionExtra } from './content';
import { useSite } from './use-site';

const NEWS_LIMIT = 6;

export interface HomeView {
  announcement?: { title: string; url: string };
  cases?: { items: CaseItem[]; subtitle: string; title: string };
  cta?: {
    primaryAction?: SiteAction;
    secondaryAction?: SiteAction;
    subtitle: string;
    title: string;
  };
  features?: { items: FeatureItem[]; subtitle: string; title: string };
  hero: HeroView;
  news: ArticleItem[];
  pricing?: { plans: PricingPlan[]; rows: PricingRow[]; subtitle: string; title: string };
  showcase?: { items: ShowcaseItem[]; title: string };
}

function items<T>(value: T[] | undefined): T[] {
  return Array.isArray(value) ? value : [];
}

/** 把服务端板块转换为模板可直接渲染的视图；缺少必要内容的板块返回 undefined，模板据此隐藏。 */
export function buildHomeView(
  sections: SectionMap,
  articles: readonly ArticleItem[],
  siteName: string,
): HomeView {
  const { announcement, cases, cta, features, pricing, showcase } = sections;
  const featureItems = items(sectionExtra<{ items?: FeatureItem[] }>(features).items);
  const showcaseItems = items(sectionExtra<{ items?: ShowcaseItem[] }>(showcase).items);
  const caseItems = items(sectionExtra<{ items?: CaseItem[] }>(cases).items);
  const pricingExtra = sectionExtra<PricingExtra>(pricing);
  const plans = items(pricingExtra.plans);
  const rows = items(pricingExtra.rows);
  const ctaExtra = sectionExtra<{ primaryAction?: SiteAction; secondaryAction?: SiteAction }>(cta);
  return {
    announcement: announcement?.title
      ? { title: announcement.title, url: announcement.linkUrl }
      : undefined,
    cases: caseItems.length
      ? { items: caseItems, subtitle: cases!.subtitle, title: cases!.title }
      : undefined,
    cta: cta?.title
      ? {
          primaryAction: ctaExtra.primaryAction,
          secondaryAction: ctaExtra.secondaryAction,
          subtitle: cta.subtitle,
          title: cta.title,
        }
      : undefined,
    features: featureItems.length
      ? { items: featureItems, subtitle: features!.subtitle, title: features!.title }
      : undefined,
    hero: heroView(sections.hero, siteName),
    news: articles.slice(0, NEWS_LIMIT),
    pricing:
      plans.length && rows.length
        ? { plans, rows, subtitle: pricing!.subtitle, title: pricing!.title }
        : undefined,
    showcase: showcaseItems.length ? { items: showcaseItems, title: showcase!.title } : undefined,
  };
}

/** 当前站点的首页视图。 */
export function useHomeView() {
  const site = useSite();
  return computed(() =>
    buildHomeView(site.state.sections as SectionMap, site.state.articles, site.siteName()),
  );
}
