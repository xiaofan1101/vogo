import { readdirSync, readFileSync } from 'node:fs';
import { extname, join } from 'node:path';

import { createApp } from 'vue';

import { getSupportLanguages } from '@vben/constants';
import { changeLocale, i18n } from '@vben/locales';

import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

type JsonValue = boolean | JsonValue[] | null | number | string | { [key: string]: JsonValue };

interface LocaleRoot {
  dir: string;
  name: string;
}

/** 支持的界面语言（与后端 i18n.Languages 一致）和 Day.js 对应的语言名。 */
const languages = {
  'ar-EG': 'ar-sa',
  'de-DE': 'de',
  'en-US': 'en',
  'es-ES': 'es',
  'fr-FR': 'fr',
  'id-ID': 'id',
  'it-IT': 'it',
  'ja-JP': 'ja',
  'ko-KR': 'ko',
  'pt-BR': 'pt-br',
  'ru-RU': 'ru',
  'th-TH': 'th',
  'tr-TR': 'tr',
  'vi-VN': 'vi',
  'zh-CN': 'zh-cn',
  'zh-TW': 'zh-tw',
} as const;
type Language = keyof typeof languages;
const languageIds = Object.keys(languages) as Language[];
/** 不该出现汉字的语言：除繁中、日文（本身用汉字）以外的语言。 */
const languagesWithoutHan = new Set<Language>(
  languageIds.filter((lang) => lang !== 'ja-JP' && lang !== 'zh-CN' && lang !== 'zh-TW'),
);
const hanPattern = /[\u3400-\u4DBF\u4E00-\u9FFF\uF900-\uFAFF]/u;

const workspaceRoot = process.cwd();
const appLocaleRoot = join(workspaceRoot, 'apps/web-antd-vogo/src/locales/langs');
const sharedLocaleRoot = join(workspaceRoot, 'packages/locales/src/langs');
const appSourceRoot = join(workspaceRoot, 'apps/web-antd-vogo/src');
const appViewRoot = join(appSourceRoot, 'views');
const sharedConsumerRoot = join(workspaceRoot, 'packages/effects');
const localizedSharedUiFiles = [
  join(workspaceRoot, 'packages/effects/common-ui/src/ui/about/about.vue'),
  join(workspaceRoot, 'packages/effects/common-ui/src/ui/dashboard/workbench/workbench-header.vue'),
];

const localeRoots: LocaleRoot[] = [
  { dir: appLocaleRoot, name: 'app' },
  { dir: sharedLocaleRoot, name: 'shared' },
];

function jsonFiles(directory: string) {
  return readdirSync(directory, { withFileTypes: true })
    .filter((entry) => entry.isFile() && extname(entry.name) === '.json')
    .map((entry) => entry.name)
    .toSorted();
}

function readJson(path: string): JsonValue {
  return JSON.parse(readFileSync(path, 'utf8')) as JsonValue;
}

function flattenLeaves(value: JsonValue, prefix = '', result = new Map<string, JsonValue>()) {
  if (Array.isArray(value)) {
    value.forEach((item, index) => {
      flattenLeaves(item, `${prefix}[${index}]`, result);
    });
  } else if (value !== null && typeof value === 'object') {
    for (const [key, child] of Object.entries(value)) {
      flattenLeaves(child, prefix ? `${prefix}.${key}` : key, result);
    }
  } else {
    result.set(prefix, value);
  }
  return result;
}

function emptyContainers(value: JsonValue, prefix = '', result: string[] = []) {
  if (Array.isArray(value)) {
    if (value.length === 0) result.push(prefix);
    value.forEach((item, index) => {
      emptyContainers(item, `${prefix}[${index}]`, result);
    });
  } else if (value !== null && typeof value === 'object') {
    const entries = Object.entries(value);
    if (entries.length === 0) result.push(prefix);
    for (const [key, child] of entries) {
      emptyContainers(child, prefix ? `${prefix}.${key}` : key, result);
    }
  }
  return result;
}

function placeholders(value: JsonValue) {
  if (typeof value !== 'string') return [];
  // 捕获组一定参与匹配，?? 只为收窄类型。
  return [...value.matchAll(/\{([^{}]+)\}/g)].map((match) => match[1] ?? '').toSorted();
}

function sourceFiles(directory: string): string[] {
  const files: string[] = [];
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    if (entry.name === '__tests__' || entry.name === 'locales' || entry.name === 'node_modules') {
      continue;
    }
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      files.push(...sourceFiles(path));
    } else if (/\.(?:ts|tsx|vue)$/.test(entry.name) && !/\.(?:spec|test)\./.test(entry.name)) {
      files.push(path);
    }
  }
  return files;
}

function catalogKeys() {
  const keys = new Set<string>();
  for (const root of localeRoots) {
    const zhDir = join(root.dir, 'zh-CN');
    for (const file of jsonFiles(zhDir)) {
      const namespace = file.replace(/\.json$/, '');
      for (const key of flattenLeaves(readJson(join(zhDir, file))).keys()) {
        keys.add(`${namespace}.${key}`);
      }
    }
  }
  return keys;
}

function withoutCommentsAndStyles(source: string) {
  return source
    .replaceAll(/<style\b[^>]*>[\s\S]*?<\/style>/gi, '')
    .replaceAll(/<!--[\s\S]*?-->/g, '')
    .replaceAll(/\/\*[\s\S]*?\*\//g, '')
    .replaceAll(/^\s*\/\/.*$/gm, '');
}

let appLocalesReady: Promise<void> | undefined;

/** 按应用实际配置初始化一次语言模块（含 antd、dayjs 语言资源）。 */
function setupAppLocales(): Promise<void> {
  appLocalesReady ??= import('..').then(({ setupI18n }) => setupI18n(createApp({})));
  return appLocalesReady;
}

/**
 * 这组用例要读遍全部语言包和源码、编译每条文案，单独跑约 2 秒；和连库测试同时跑、机器忙时会超过默认的 5 秒。
 */
const LOCALE_SCAN_TIMEOUT_MS = 30_000;

describe('locale completeness', { timeout: LOCALE_SCAN_TIMEOUT_MS }, () => {
  const knownKeys = catalogKeys();

  it('keeps every language catalog structurally identical to Chinese', () => {
    const chineseInOtherScripts: string[] = [];
    for (const root of localeRoots) {
      const zhDir = join(root.dir, 'zh-CN');
      const zhFiles = jsonFiles(zhDir);
      for (const lang of languageIds) {
        const langDir = join(root.dir, lang);
        expect(jsonFiles(langDir), `${root.name}/${lang} locale file set`).toEqual(zhFiles);

        for (const file of zhFiles) {
          const langJson = readJson(join(langDir, file));
          const zhJson = readJson(join(zhDir, file));
          const texts = flattenLeaves(langJson);
          const zh = flattenLeaves(zhJson);

          expect([...texts.keys()].toSorted(), `${root.name}/${lang}/${file} key set`).toEqual(
            [...zh.keys()].toSorted(),
          );
          expect(
            emptyContainers(langJson),
            `${root.name}/${lang}/${file} empty containers`,
          ).toEqual([]);

          for (const [key, value] of texts) {
            const zhValue = zh.get(key);
            const where = `${root.name}/${lang}/${file}:${key}`;
            expect(typeof value, `${where} leaf type`).toBe(typeof zhValue);
            expect(placeholders(value), `${where} placeholders`).toEqual(
              placeholders(zhValue ?? null),
            );
            // 非字符串叶子不检查文字内容：取不到文字时按 null 处理，下面的断言自然通过。
            const text = typeof value === 'string' ? value : null;
            expect(value, `${where} empty value`).not.toBeNull();
            expect(text?.trim(), `${where} empty string`).not.toBe('');
            if (languagesWithoutHan.has(lang) && hanPattern.test(text ?? '')) {
              chineseInOtherScripts.push(where);
            }
          }
        }
      }
    }
    expect(chineseInOtherScripts).toEqual([]);
  });

  it('offers every supported language in the language menu', async () => {
    await setupAppLocales();
    expect(
      getSupportLanguages()
        .map(({ value }) => value)
        .toSorted(),
    ).toEqual([...languageIds].toSorted());
  });

  it('resolves every static application translation key', () => {
    const missing: string[] = [];
    const staticKeyPattern = /\$t\(\s*(['"])([^'"]+)\1/g;

    for (const root of [appSourceRoot, sharedConsumerRoot]) {
      for (const file of sourceFiles(root)) {
        const source = readFileSync(file, 'utf8');
        for (const match of source.matchAll(staticKeyPattern)) {
          const key = match[2];
          if (key && !knownKeys.has(key)) {
            const line = source.slice(0, match.index).split('\n').length;
            missing.push(`${file}:${line} -> ${key}`);
          }
        }
      }
    }

    expect(missing).toEqual([]);
  });

  it('keeps localized production UI free of hard-coded Chinese text and punctuation', () => {
    const hardCoded: string[] = [];
    for (const file of [...sourceFiles(appViewRoot), ...localizedSharedUiFiles]) {
      const source = withoutCommentsAndStyles(readFileSync(file, 'utf8'));
      // 汉字，以及中文标点（、。「」等）和全角符号（（）：，等）：英文界面里也会原样显示。
      for (const match of source.matchAll(
        /[\u3000-\u303F\u3400-\u4DBF\u4E00-\u9FFF\uF900-\uFAFF\uFF00-\uFFEF]+/gu,
      )) {
        const line = source.slice(0, match.index).split('\n').length;
        hardCoded.push(`${file}:${line} -> ${match[0]}`);
      }
    }

    expect(hardCoded).toEqual([]);
  });

  it('does not fall back from English to Chinese for a missing key', async () => {
    await setupAppLocales();
    expect(i18n.global.fallbackLocale.value).toBe(false);

    const previousLocale = i18n.global.locale.value;
    const previousEn = i18n.global.getLocaleMessage('en-US');
    const previousZh = i18n.global.getLocaleMessage('zh-CN');
    try {
      i18n.global.setLocaleMessage('en-US', {});
      i18n.global.setLocaleMessage('zh-CN', {
        localeContract: { missing: '不应回退到中文' },
      });
      i18n.global.locale.value = 'en-US';
      expect(i18n.global.t('localeContract.missing')).toBe('localeContract.missing');
    } finally {
      i18n.global.setLocaleMessage('en-US', previousEn);
      i18n.global.setLocaleMessage('zh-CN', previousZh);
      i18n.global.locale.value = previousLocale;
    }
  });

  // 构建时 unplugin-vue-i18n 会预编译全部词条，语法错误会让构建失败；
  // 字面量花括号必须写成 {'{'} 这类字面插值。
  it.each(languageIds)(
    'compiles every %s catalog message with the vue-i18n message syntax',
    async (lang) => {
      await setupAppLocales();
      const previousLocale = i18n.global.locale.value;
      const invalid: string[] = [];
      try {
        expect(await changeLocale(lang)).toBe(true);
        for (const key of knownKeys) {
          try {
            i18n.global.t(key);
          } catch (error) {
            invalid.push(`${lang} ${key}: ${String(error).split('\n')[0]}`);
          }
        }
      } finally {
        await changeLocale(previousLocale);
      }
      expect(invalid).toEqual([]);
    },
  );

  it('preserves literal braces and pipes in Chinese messages', async () => {
    await setupAppLocales();
    const previousLocale = i18n.global.locale.value;
    try {
      expect(await changeLocale('zh-CN')).toBe(true);
      expect(i18n.global.t('operations.sms.placeholderHint')).toBe(
        '使用 {{variable}} 引用短信变量',
      );
      // 字面的 | 要写成 {'|'}，否则被当成复数分隔，只显示前半句。
      expect(i18n.global.t('cms.site.fields.links')).toBe('链接（每行一条：文字|地址）');
    } finally {
      await changeLocale(previousLocale);
    }
  });

  it('switches date formatting and all three table sort hints to every supported language', async () => {
    const previousLocale = dayjs.locale();
    try {
      await setupAppLocales();
      const { antdLocale } = await import('..');

      for (const lang of languageIds) {
        expect(await changeLocale(lang)).toBe(true);
        expect(dayjs.locale(), lang).toBe(languages[lang]);
        const table = antdLocale.value?.Table;
        for (const hint of ['triggerAsc', 'triggerDesc', 'cancelSort'] as const) {
          expect(table?.[hint], `${lang}.${hint}`).toBeTruthy();
        }
      }
    } finally {
      await changeLocale('zh-CN');
      dayjs.locale(previousLocale);
    }
  });

  it('writes a switched language back to preferences for request headers', async () => {
    const { preferences } = await import('@vben/preferences');
    await setupAppLocales();

    expect(await changeLocale('zh-CN')).toBe(true);
    expect(preferences.app.locale).toBe('zh-CN');

    expect(await changeLocale('en-US')).toBe(true);
    expect(preferences.app.locale).toBe('en-US');
  });
});
