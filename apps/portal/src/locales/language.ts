/** 门户支持的语言，与后台、后端翻译表的语言一致；每种语言一个 locales/<语言>.json。 */
export const PORTAL_LANGUAGES = [
  'zh-CN',
  'en-US',
  'zh-TW',
  'ja-JP',
  'ko-KR',
  'fr-FR',
  'de-DE',
] as const;

export type PortalLanguage = (typeof PORTAL_LANGUAGES)[number];

const FALLBACK_LANGUAGE: PortalLanguage = 'en-US';

const languageByBase: Record<string, PortalLanguage> = {
  de: 'de-DE',
  en: 'en-US',
  fr: 'fr-FR',
  ja: 'ja-JP',
  ko: 'ko-KR',
};

function supportedLanguage(tag: string): PortalLanguage | undefined {
  let locale: Intl.Locale;
  try {
    locale = new Intl.Locale(tag).maximize();
  } catch {
    return undefined;
  }
  if (locale.language === 'zh') return locale.script === 'Hant' ? 'zh-TW' : 'zh-CN';
  return languageByBase[locale.language];
}

/**
 * 按浏览器语言的先后取第一个支持的语言，规则与后端判定 Accept-Language 相同：中文按书写体系分简繁
 * （zh-TW、zh-HK、zh-MO、zh-Hant 是繁体），都不支持时用英文。
 */
export function pickPortalLanguage(preferred: readonly string[]): PortalLanguage {
  for (const tag of preferred) {
    const language = supportedLanguage(tag);
    if (language) return language;
  }
  return FALLBACK_LANGUAGE;
}

function browserLanguages(): readonly string[] {
  if (typeof navigator === 'undefined') return [];
  return navigator.languages?.length ? navigator.languages : [navigator.language];
}

export const portalLanguage = pickPortalLanguage(browserLanguages());
