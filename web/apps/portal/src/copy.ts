import { messages } from './messages';

/** 门户页面文字，按浏览器语言加载（规则见 locales/language.ts，文字在 locales/<语言>.json 的 site 下）。 */
export const copy = messages.site;

/** 开发者中心的页面文字（locales/<语言>.json 的 developer 下）。 */
export const developerCopy = messages.developer;

export function interpolate(value: string, parameters: Record<string, number | string>) {
  return value.replaceAll(/\{([^{}]+)\}/g, (_match, key: string) => String(parameters[key] ?? ''));
}
