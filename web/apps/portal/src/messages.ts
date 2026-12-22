import type ChineseMessages from './locales/zh-CN.json';

import { portalLanguage } from './locales/language';

export type PortalMessages = typeof ChineseMessages;

// 只加载当前语言的文案；各语言文件的键、占位符与中文相同，由 locales/language.test.ts 检查。
const loaders = import.meta.glob<PortalMessages>('./locales/*.json', { import: 'default' });

async function loadMessages(): Promise<PortalMessages> {
  const load = loaders[`./locales/${portalLanguage}.json`];
  if (!load) throw new Error(`Portal messages for ${portalLanguage} are missing.`);
  return load();
}

/** 门户的全部界面文字：site 是页面文字，auth 是登录与账号安全文字。 */
export const messages = await loadMessages();
