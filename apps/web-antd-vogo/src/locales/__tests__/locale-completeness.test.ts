import { readdirSync, readFileSync } from 'node:fs';
import { extname, join } from 'node:path';

import { createApp } from 'vue';

import { changeLocale, i18n } from '@vben/locales';

import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

type JsonValue = boolean | JsonValue[] | null | number | string | { [key: string]: JsonValue };

interface LocaleRoot {
  en: string;
  name: string;
  zh: string;
}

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
  {
    en: join(appLocaleRoot, 'en-US'),
    name: 'app',
    zh: join(appLocaleRoot, 'zh-CN'),
  },
  {
    en: join(sharedLocaleRoot, 'en-US'),
    name: 'shared',
    zh: join(sharedLocaleRoot, 'zh-CN'),
  },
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
    for (const file of jsonFiles(root.en)) {
      const namespace = file.replace(/\.json$/, '');
      for (const key of flattenLeaves(readJson(join(root.en, file))).keys()) {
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

/** 按应用实际配置初始化一次语言模块（含 antd、dayjs、vxe 语言资源）。 */
function setupAppLocales(): Promise<void> {
  appLocalesReady ??= import('..').then(({ setupI18n }) => setupI18n(createApp({})));
  return appLocalesReady;
}

describe('locale completeness', () => {
  it('keeps Chinese and English catalogs structurally identical', () => {
    for (const root of localeRoots) {
      const enFiles = jsonFiles(root.en);
      const zhFiles = jsonFiles(root.zh);
      expect(enFiles, `${root.name} locale file set`).toEqual(zhFiles);

      for (const file of enFiles) {
        const enJson = readJson(join(root.en, file));
        const zhJson = readJson(join(root.zh, file));
        const en = flattenLeaves(enJson);
        const zh = flattenLeaves(zhJson);

        expect([...en.keys()].toSorted(), `${root.name}/${file} key set`).toEqual(
          [...zh.keys()].toSorted(),
        );
        expect(emptyContainers(enJson), `${root.name}/en-US/${file} empty containers`).toEqual([]);
        expect(emptyContainers(zhJson), `${root.name}/zh-CN/${file} empty containers`).toEqual([]);

        for (const [key, enValue] of en) {
          const zhValue = zh.get(key);
          expect(typeof enValue, `${root.name}/${file}:${key} leaf type`).toBe(typeof zhValue);
          expect(placeholders(enValue), `${root.name}/${file}:${key} placeholders`).toEqual(
            placeholders(zhValue ?? null),
          );
          // 非字符串叶子不检查文字内容：取不到文字时按 null 处理，下面的断言自然通过。
          const enText = typeof enValue === 'string' ? enValue : null;
          const zhText = typeof zhValue === 'string' ? zhValue : null;
          expect(enValue, `${root.name}/en-US/${file}:${key} empty value`).not.toBeNull();
          expect(enText?.trim(), `${root.name}/en-US/${file}:${key} empty string`).not.toBe('');
          expect(enText ?? '', `${root.name}/en-US/${file}:${key} contains Chinese`).not.toMatch(
            /[\u3400-\u4DBF\u4E00-\u9FFF\uF900-\uFAFF]/u,
          );
          expect(zhValue, `${root.name}/zh-CN/${file}:${key} empty value`).not.toBeNull();
          expect(zhText?.trim(), `${root.name}/zh-CN/${file}:${key} empty string`).not.toBe('');
        }
      }
    }
  });

  it('resolves every static application translation key', () => {
    const knownKeys = catalogKeys();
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
  it('compiles every catalog message with the vue-i18n message syntax', async () => {
    await setupAppLocales();
    const keys = [...catalogKeys()];
    const invalid: string[] = [];
    try {
      for (const lang of ['zh-CN', 'en-US']) {
        expect(await changeLocale(lang)).toBe(true);
        for (const key of keys) {
          try {
            i18n.global.t(key);
          } catch (error) {
            invalid.push(`${lang} ${key}: ${String(error).split('\n')[0]}`);
          }
        }
      }
    } finally {
      await changeLocale('zh-CN');
    }

    expect(invalid).toEqual([]);
    expect(i18n.global.t('operations.sms.placeholderHint')).toBe('使用 {{variable}} 引用短信变量');
  });

  it('switches Day.js in both directions', async () => {
    const previousLocale = dayjs.locale();
    try {
      await setupAppLocales();

      expect(await changeLocale('zh-CN')).toBe(true);
      expect(dayjs.locale()).toBe('zh-cn');

      expect(await changeLocale('en-US')).toBe(true);
      expect(dayjs.locale()).toBe('en');
    } finally {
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
