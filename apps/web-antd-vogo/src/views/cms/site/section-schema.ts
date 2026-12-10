import type { CmsSiteApi } from '#/api/cms/site';

/** 官网模板，顺序与服务端一致。 */
export const SITE_TEMPLATES: CmsSiteApi.SiteTemplate[] = ['clean', 'gradient', 'midnight'];

/** 各模板未设置品牌色时的默认色，与门户 TEMPLATE_BRAND_COLORS 一致。 */
export const TEMPLATE_BRAND_COLORS: Record<CmsSiteApi.SiteTemplate, string> = {
  clean: '#1d4ed8',
  gradient: '#6d28d9',
  midnight: '#10b981',
};

/** 官网首页板块，顺序即门户呈现顺序。 */
export const SITE_SECTION_CODES = [
  'announcement',
  'hero',
  'features',
  'showcase',
  'pricing',
  'cases',
  'cta',
  'footer',
] as const;

/** 板块可选图标，与服务端 SiteIcons 一致。 */
export const SITE_ICONS = [
  'layers',
  'users',
  'file-text',
  'sliders',
  'cpu',
  'activity',
  'shield',
  'bell',
  'git-branch',
  'globe',
  'database',
  'lock',
  'zap',
  'cloud',
  'bar-chart',
  'message-square',
] as const;

export type SectionState = 'disabled' | 'empty' | 'fallback' | 'visible';

const FALLBACK_SECTIONS = new Set(['footer', 'hero']);

/** 首屏与页脚始终出现在官网：未配置或停用时门户使用默认内容。 */
export function isAlwaysShown(code: string): boolean {
  return FALLBACK_SECTIONS.has(code);
}

/** 后台展示的板块状态：首屏与页脚未配置或停用时使用门户兜底，其余未配置即隐藏。 */
export function sectionState(section: CmsSiteApi.Section): SectionState {
  if (isAlwaysShown(section.code)) {
    return section.configured && section.status === 1 ? 'visible' : 'fallback';
  }
  if (!section.configured) {
    return 'empty';
  }
  if (section.status !== 1) {
    return 'disabled';
  }
  return section.visible ? 'visible' : 'empty';
}

/** 返回板块结构化字段的空模板。 */
export function emptyExtra(code: string): Record<string, unknown> {
  switch (code) {
    case 'cases':
    case 'features':
    case 'showcase': {
      return { items: [] };
    }
    case 'cta':
    case 'hero': {
      return { primaryAction: { text: '', url: '' }, secondaryAction: { text: '', url: '' } };
    }
    case 'footer': {
      return { columns: [] };
    }
    case 'pricing': {
      return { plans: [], rows: [] };
    }
    default: {
      return {};
    }
  }
}

export interface SiteAction {
  text: string;
  url: string;
}

export interface FeatureDraft {
  description: string;
  icon: string;
  /** 每行一条要点。 */
  points: string;
  title: string;
}

export interface ShowcasePointDraft {
  text: string;
  title: string;
}

export interface ShowcaseDraft {
  description: string;
  image: string;
  kicker: string;
  link: SiteAction;
  points: ShowcasePointDraft[];
  title: string;
}

export interface PlanDraft {
  highlighted: boolean;
  name: string;
  note: string;
}

export interface RowDraft {
  label: string;
  values: string[];
}

export interface CaseDraft {
  logo: string;
  name: string;
  summary: string;
}

export interface FooterColumnDraft {
  /** 每行一条，格式为“文字|地址”。 */
  links: string;
  title: string;
}

/** 编辑弹窗使用的扁平草稿，覆盖所有板块的结构化字段。 */
export interface SectionDraft {
  badge: string;
  cases: CaseDraft[];
  columns: FooterColumnDraft[];
  content: string;
  features: FeatureDraft[];
  /** 每行一条亮点。 */
  highlights: string;
  image: string;
  linkUrl: string;
  plans: PlanDraft[];
  primaryAction: SiteAction;
  rows: RowDraft[];
  secondaryAction: SiteAction;
  showcase: ShowcaseDraft[];
  status: number;
  subtitle: string;
  title: string;
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function asArray(value: unknown): unknown[] {
  return Array.isArray(value) ? value : [];
}

const SECTION_COUNT_KEYS: Record<string, string> = {
  cases: 'items',
  features: 'items',
  footer: 'columns',
  pricing: 'plans',
  showcase: 'items',
};

/** 列表类板块的条目数（版本对比按版本数、页脚按栏目数），非列表板块返回 undefined。 */
export function sectionItemCount(section: CmsSiteApi.Section): number | undefined {
  const key = SECTION_COUNT_KEYS[section.code];
  return key ? asArray(section.extra[key]).length : undefined;
}

function asString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function toAction(value: unknown): SiteAction {
  const record = asRecord(value);
  return { text: asString(record.text), url: asString(record.url) };
}

function toLines(value: string): string[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);
}

function parseLinks(value: string): SiteAction[] {
  return toLines(value).map((line) => {
    const [text = '', ...rest] = line.split('|');
    return { text: text.trim(), url: rest.join('|').trim() };
  });
}

/** 把接口返回的板块转换为编辑草稿。 */
export function toDraft(section: CmsSiteApi.Section): SectionDraft {
  const extra = { ...emptyExtra(section.code), ...section.extra };
  return {
    badge: asString(extra.badge),
    cases: asArray(extra.items)
      .map((value) => asRecord(value))
      .map((item) => ({
        logo: asString(item.logo),
        name: asString(item.name),
        summary: asString(item.summary),
      })),
    columns: asArray(extra.columns)
      .map((value) => asRecord(value))
      .map((column) => ({
        links: asArray(column.links)
          .map((value) => toAction(value))
          .map((link) => `${link.text}|${link.url}`)
          .join('\n'),
        title: asString(column.title),
      })),
    content: section.content,
    features: asArray(extra.items)
      .map((value) => asRecord(value))
      .map((item) => ({
        description: asString(item.description),
        icon: asString(item.icon),
        points: asArray(item.points)
          .map((value) => asString(value))
          .join('\n'),
        title: asString(item.title),
      })),
    highlights: asArray(extra.highlights)
      .map((value) => asString(value))
      .join('\n'),
    image: section.image,
    linkUrl: section.linkUrl,
    plans: asArray(extra.plans)
      .map((value) => asRecord(value))
      .map((plan) => ({
        highlighted: plan.highlighted === true,
        name: asString(plan.name),
        note: asString(plan.note),
      })),
    primaryAction: toAction(extra.primaryAction),
    rows: asArray(extra.rows)
      .map((value) => asRecord(value))
      .map((row) => ({
        label: asString(row.label),
        values: asArray(row.values).map((value) => asString(value)),
      })),
    secondaryAction: toAction(extra.secondaryAction),
    showcase: asArray(extra.items)
      .map((value) => asRecord(value))
      .map((item) => ({
        description: asString(item.description),
        image: asString(item.image),
        kicker: asString(item.kicker),
        link: toAction(item.link),
        points: asArray(item.points)
          .map((value) => asRecord(value))
          .map((point) => ({ text: asString(point.text), title: asString(point.title) })),
        title: asString(item.title),
      })),
    status: section.status,
    subtitle: section.subtitle,
    title: section.title,
  };
}

function draftExtra(code: string, draft: SectionDraft): Record<string, unknown> {
  switch (code) {
    case 'cases': {
      return { items: draft.cases };
    }
    case 'cta': {
      return { primaryAction: draft.primaryAction, secondaryAction: draft.secondaryAction };
    }
    case 'features': {
      return { items: draft.features.map((item) => ({ ...item, points: toLines(item.points) })) };
    }
    case 'footer': {
      return {
        columns: draft.columns.map((column) => ({
          links: parseLinks(column.links),
          title: column.title,
        })),
      };
    }
    case 'hero': {
      return {
        badge: draft.badge,
        highlights: toLines(draft.highlights),
        primaryAction: draft.primaryAction,
        secondaryAction: draft.secondaryAction,
      };
    }
    case 'pricing': {
      return alignPricingRows({ plans: draft.plans, rows: draft.rows });
    }
    case 'showcase': {
      return { items: draft.showcase };
    }
    default: {
      return {};
    }
  }
}

/** 把编辑草稿转换为保存参数，只携带该板块需要的结构化字段。 */
export function fromDraft(code: string, draft: SectionDraft): CmsSiteApi.SectionParams {
  return {
    code,
    content: draft.content,
    extra: draftExtra(code, draft),
    image: draft.image,
    linkUrl: draft.linkUrl,
    status: isAlwaysShown(code) ? 1 : draft.status,
    subtitle: draft.subtitle,
    title: draft.title,
  };
}

interface PricingRow {
  label?: string;
  values?: string[];
}

interface PricingExtra {
  plans?: unknown[];
  rows?: PricingRow[];
}

/** 让每个对比行的取值数量与版本数量一致，不足补 no，多余截断；返回新对象。 */
export function alignPricingRows<T extends PricingExtra>(extra: T): T {
  const size = extra.plans?.length ?? 0;
  const rows = (extra.rows ?? []).map((row) => {
    const values = (row.values ?? []).slice(0, size).map((value) => value.trim() || 'no');
    while (values.length < size) {
      values.push('no');
    }
    return { ...row, values };
  });
  return { ...extra, rows };
}

/** 新增版本，每个对比行同步补一列“不支持”；返回新草稿。 */
export function addPlan(draft: SectionDraft): SectionDraft {
  return {
    ...draft,
    plans: [...draft.plans, { highlighted: false, name: '', note: '' }],
    rows: draft.rows.map((row) => ({ ...row, values: [...row.values, 'no'] })),
  };
}

/** 删除版本，同时删除每个对比行中对应位置的取值；返回新草稿。 */
export function removePlan(draft: SectionDraft, index: number): SectionDraft {
  return {
    ...draft,
    plans: draft.plans.filter((_, planIndex) => planIndex !== index),
    rows: draft.rows.map((row) => ({
      ...row,
      values: row.values.filter((_, valueIndex) => valueIndex !== index),
    })),
  };
}

/** 与服务端一致：只有 https 地址或以单个 / 开头的站内路径可作为官网图片。 */
export function isPreviewableImage(url: string): boolean {
  const value = url.trim();
  if (value.startsWith('/')) return !value.startsWith('//') && !/[\s\\]/.test(value);
  return /^https:\/\/[^\s/]/i.test(value);
}
