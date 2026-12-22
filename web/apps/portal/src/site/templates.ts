export type SiteTemplate = 'clean' | 'gradient' | 'midnight';

export const SITE_TEMPLATES: SiteTemplate[] = ['clean', 'gradient', 'midnight'];

/** 各模板在租户未设置品牌色时使用的默认色。 */
export const TEMPLATE_BRAND_COLORS: Record<SiteTemplate, string> = {
  clean: '#1d4ed8',
  gradient: '#6d28d9',
  midnight: '#10b981',
};

const BRAND_COLOR_PATTERN = /^#[0-9a-f]{6}$/i;

function isSiteTemplate(value: null | string | undefined): value is SiteTemplate {
  return SITE_TEMPLATES.includes(value as SiteTemplate);
}

/** 预览参数合法时优先，其次使用站点配置，否则回退 clean。 */
export function resolveTemplate(config: string | undefined, preview: null | string): SiteTemplate {
  if (isSiteTemplate(preview)) return preview;
  if (isSiteTemplate(config)) return config;
  return 'clean';
}

/** 合法品牌色原样使用，否则回退模板默认色。 */
export function resolveBrandColor(color: string | undefined, template: SiteTemplate): string {
  const value = color?.trim() ?? '';
  return BRAND_COLOR_PATTERN.test(value) ? value : TEMPLATE_BRAND_COLORS[template];
}
