import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import { pickPortalLanguage, PORTAL_LANGUAGES, portalDirection } from './language';

const localeDir = join(process.cwd(), 'apps/portal/src/locales');

type Json = string | { [key: string]: Json };

function leaves(value: Json, prefix = '', out = new Map<string, string>()) {
  if (typeof value === 'string') {
    out.set(prefix, value);
    return out;
  }
  for (const [key, child] of Object.entries(value))
    leaves(child, prefix ? `${prefix}.${key}` : key, out);
  return out;
}

function placeholders(text: string) {
  return [...text.matchAll(/\{([^{}]+)\}/g)].map((match) => match[1]).toSorted();
}

function readLocale(lang: string) {
  return leaves(JSON.parse(readFileSync(join(localeDir, `${lang}.json`), 'utf8')) as Json);
}

describe('portal language', () => {
  it('follows the browser languages in order and tells Traditional from Simplified Chinese', () => {
    const cases: [string[], string][] = [
      [['zh-CN'], 'zh-CN'],
      [['zh'], 'zh-CN'],
      [['zh-SG'], 'zh-CN'],
      [['zh-TW'], 'zh-TW'],
      [['zh-HK', 'en'], 'zh-TW'],
      [['zh-Hant'], 'zh-TW'],
      [['ja'], 'ja-JP'],
      [['ko-KR'], 'ko-KR'],
      [['fr-CA'], 'fr-FR'],
      [['de-AT'], 'de-DE'],
      [['en-GB', 'zh-CN'], 'en-US'],
      [['nl-NL', 'de'], 'de-DE'],
      [['es-MX'], 'es-ES'],
      [['pt-PT'], 'pt-BR'],
      [['ru'], 'ru-RU'],
      [['it-CH'], 'it-IT'],
      [['vi'], 'vi-VN'],
      [['th-TH'], 'th-TH'],
      [['id'], 'id-ID'],
      [['tr'], 'tr-TR'],
      [['ar-SA'], 'ar-EG'],
      [['nl-NL', 'pl'], 'en-US'],
      [['not a tag'], 'en-US'],
      [[], 'en-US'],
    ];
    for (const [preferred, want] of cases) {
      expect(pickPortalLanguage(preferred), preferred.join(',')).toBe(want);
    }
  });

  it('lays Arabic out right to left and everything else left to right', () => {
    expect(PORTAL_LANGUAGES.filter((lang) => portalDirection(lang) === 'rtl')).toEqual(['ar-EG']);
  });

  it('keeps every language file identical to Chinese in keys and placeholders', () => {
    const files = readdirSync(localeDir)
      .filter((name) => name.endsWith('.json'))
      .map((name) => name.replace(/\.json$/, ''))
      .toSorted();
    expect(files).toEqual([...PORTAL_LANGUAGES].toSorted());
    const zh = readLocale('zh-CN');
    // 中文里本来为空的连接词（如两份协议之间）在其他语言里可以有内容，反之不行。
    const emptyTexts: string[] = [];
    for (const lang of PORTAL_LANGUAGES) {
      const texts = readLocale(lang);
      expect([...texts.keys()].toSorted(), lang).toEqual([...zh.keys()].toSorted());
      for (const [key, text] of texts) {
        const zhText = zh.get(key) ?? '';
        if (zhText.trim() && !text.trim()) emptyTexts.push(`${lang} ${key}`);
        expect(placeholders(text), `${lang} ${key}`).toEqual(placeholders(zhText));
      }
    }
    expect(emptyTexts).toEqual([]);
  });
});
