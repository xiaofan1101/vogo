import type { Locale } from 'ant-design-vue/es/locale';

import type { App } from 'vue';

import type { LocaleSetupOptions } from '@vben/locales';

import type { MenuTitleSource } from '#/router/menu-titles';

import {
  $t,
  $te,
  setupI18n as coreSetup,
  createDayjsLocale,
  createMessageLoader,
  createUiLocale,
  defineLocaleConfig,
} from '@vben/locales';
import { vxeLocaleAdapter, vxeLocales } from '@vben/plugins/vxe-table/locales';
import { preferences, preferencesManager, updatePreferences } from '@vben/preferences';

import dayjs from 'dayjs';

import { createMenuTitleAdapter } from './menu-title-adapter';

const { adapter: ui, locale: antdLocale } = createUiLocale<Locale>();

// Ant Design Vue 的这三个语言包缺少表头排序提示，只补齐表格文案，不改动第三方模块。
function withSortHints(
  resource: { default: Locale },
  hints: Required<Pick<NonNullable<Locale['Table']>, 'cancelSort' | 'triggerAsc' | 'triggerDesc'>>,
) {
  const locale = resource.default;
  return { default: { ...locale, Table: { ...hints, ...locale.Table } } };
}

let menuTitleSource: MenuTitleSource | undefined;

/** 登录后才有菜单；路由建好后由 bootstrap 登记，切换语言时用它按新语言取内置菜单标题。 */
export function registerMenuTitleSource(source: MenuTitleSource): void {
  menuTitleSource = source;
}

const menuTitleAdapter = createMenuTitleAdapter(() => menuTitleSource);
/** 菜单标题不是静态资源，各语言共用一个占位加载函数，实际按语言取在 menuTitleAdapter 里。 */
const noMenuTitleResource = async () => null;

/**
 * 应用语言包、第三方组件库（antd、dayjs、vxe-table）的语言资源和后端返回的内置菜单标题。
 * 切换语言时由 @vben/locales 统一加载、整体生效，失败时整体回滚。
 */
const localeConfig = defineLocaleConfig({
  adapters: {
    dayjs: createDayjsLocale(dayjs.locale),
    menuTitles: menuTitleAdapter,
    ui,
    vxe: vxeLocaleAdapter,
  },
  languages: {
    'zh-CN': {
      label: '简体中文',
      resources: {
        dayjs: () => import('dayjs/locale/zh-cn'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/zh_CN'),
        vxe: vxeLocales['zh-CN'],
      },
    },
    'en-US': {
      label: 'English',
      resources: {
        dayjs: () => import('dayjs/locale/en'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/en_US'),
        vxe: vxeLocales['en-US'],
      },
    },
    'zh-TW': {
      label: '繁體中文',
      resources: {
        dayjs: () => import('dayjs/locale/zh-tw'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/zh_TW'),
        vxe: vxeLocales['zh-TW'],
      },
    },
    'ja-JP': {
      label: '日本語',
      resources: {
        dayjs: () => import('dayjs/locale/ja'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/ja_JP'),
        vxe: vxeLocales['ja-JP'],
      },
    },
    'ko-KR': {
      label: '한국어',
      resources: {
        dayjs: () => import('dayjs/locale/ko'),
        menuTitles: noMenuTitleResource,
        ui: async () =>
          withSortHints(await import('ant-design-vue/es/locale/ko_KR'), {
            triggerAsc: '오름차순으로 정렬',
            triggerDesc: '내림차순으로 정렬',
            cancelSort: '정렬 취소',
          }),
        vxe: vxeLocales['ko-KR'],
      },
    },
    'fr-FR': {
      label: 'Français',
      resources: {
        dayjs: () => import('dayjs/locale/fr'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/fr_FR'),
        vxe: vxeLocales['fr-FR'],
      },
    },
    'de-DE': {
      label: 'Deutsch',
      resources: {
        dayjs: () => import('dayjs/locale/de'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/de_DE'),
        vxe: vxeLocales['de-DE'],
      },
    },
    'es-ES': {
      label: 'Español',
      resources: {
        dayjs: () => import('dayjs/locale/es'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/es_ES'),
        vxe: vxeLocales['es-ES'],
      },
    },
    'pt-BR': {
      label: 'Português (Brasil)',
      resources: {
        dayjs: () => import('dayjs/locale/pt-br'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/pt_BR'),
        vxe: vxeLocales['pt-BR'],
      },
    },
    'ru-RU': {
      label: 'Русский',
      resources: {
        dayjs: () => import('dayjs/locale/ru'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/ru_RU'),
        vxe: vxeLocales['ru-RU'],
      },
    },
    'it-IT': {
      label: 'Italiano',
      resources: {
        dayjs: () => import('dayjs/locale/it'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/it_IT'),
        vxe: vxeLocales['it-IT'],
      },
    },
    'vi-VN': {
      label: 'Tiếng Việt',
      resources: {
        dayjs: () => import('dayjs/locale/vi'),
        menuTitles: noMenuTitleResource,
        ui: async () =>
          withSortHints(await import('ant-design-vue/es/locale/vi_VN'), {
            triggerAsc: 'Sắp xếp tăng dần',
            triggerDesc: 'Sắp xếp giảm dần',
            cancelSort: 'Hủy sắp xếp',
          }),
        vxe: vxeLocales['vi-VN'],
      },
    },
    'th-TH': {
      label: 'ไทย',
      resources: {
        dayjs: () => import('dayjs/locale/th'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/th_TH'),
        vxe: vxeLocales['th-TH'],
      },
    },
    'id-ID': {
      label: 'Bahasa Indonesia',
      resources: {
        dayjs: () => import('dayjs/locale/id'),
        menuTitles: noMenuTitleResource,
        ui: async () =>
          withSortHints(await import('ant-design-vue/es/locale/id_ID'), {
            triggerAsc: 'Urutkan naik',
            triggerDesc: 'Urutkan turun',
            cancelSort: 'Batalkan pengurutan',
          }),
        vxe: vxeLocales['id-ID'],
      },
    },
    'tr-TR': {
      label: 'Türkçe',
      resources: {
        dayjs: () => import('dayjs/locale/tr'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/tr_TR'),
        vxe: vxeLocales['tr-TR'],
      },
    },
    'ar-EG': {
      label: 'العربية',
      resources: {
        dayjs: () => import('dayjs/locale/ar-sa'),
        menuTitles: noMenuTitleResource,
        ui: () => import('ant-design-vue/es/locale/ar_EG'),
        vxe: vxeLocales['ar-EG'],
      },
    },
  },
  loadMessages: createMessageLoader(import.meta.glob('./langs/**/*.json')),
});

export type AppLocale = keyof typeof localeConfig.languages;

async function setupI18n(app: App, options: LocaleSetupOptions = {}) {
  await coreSetup(app, {
    ...localeConfig,
    defaultLocale: preferencesManager.getInitialPreferences().app.locale,
    initialLocale: preferences.app.locale,
    // 英文界面缺翻译时显示 key，不回退成中文。
    messageFallback: false,
    missingWarn: !import.meta.env.PROD,
    ...options,
    // 语言切换生效后写回偏好：接口请求头 Accept-Language 等读取 preferences.app.locale。
    onLocaleChanged(locale) {
      if (preferences.app.locale !== locale) {
        updatePreferences({ app: { locale } });
      }
      return options.onLocaleChanged?.(locale);
    },
  });
}

export { $t, $te, antdLocale, setupI18n };
