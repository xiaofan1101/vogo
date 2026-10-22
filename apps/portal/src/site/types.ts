/** 官网板块 code，顺序与服务端一致。 */
export type SiteSectionCode =
  | 'announcement'
  | 'cases'
  | 'cta'
  | 'features'
  | 'footer'
  | 'hero'
  | 'pricing'
  | 'showcase';

export interface SiteAction {
  text: string;
  url: string;
}

export interface HeroExtra {
  badge?: string;
  highlights?: string[];
  primaryAction?: SiteAction;
  secondaryAction?: SiteAction;
}

export interface FeatureItem {
  description?: string;
  icon: string;
  points?: string[];
  title: string;
}

export interface ShowcasePoint {
  text?: string;
  title: string;
}

export interface ShowcaseItem {
  description?: string;
  image?: string;
  kicker?: string;
  link?: SiteAction;
  points?: ShowcasePoint[];
  title: string;
}

export interface PricingPlan {
  highlighted: boolean;
  name: string;
  note?: string;
}

export interface PricingRow {
  label: string;
  values: string[];
}

export interface PricingExtra {
  plans?: PricingPlan[];
  rows?: PricingRow[];
}

export interface CaseItem {
  logo?: string;
  name: string;
  summary?: string;
}

export interface FooterColumn {
  links: SiteAction[];
  title: string;
}

export interface FooterExtra {
  columns?: FooterColumn[];
  icp?: string;
}
