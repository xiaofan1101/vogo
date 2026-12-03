import type { Preferences } from '@vben/preferences';
import type { ThemeModeType } from '@vben/types';

import { ref } from 'vue';

import { preferences, preferencesManager, updatePreferences } from '@vben/preferences';

import { getTenantPublicConfigApi, type TenantPublicApi } from '#/api/core/tenant';
import { $t } from '#/locales';

/** 平台内置的系统名称，显示时换成当前语言的写法。 */
export const BUILT_IN_SYSTEM_NAME = 'Vogo SaaS 平台';

const APPEARANCES = new Set<ThemeModeType>(['auto', 'dark', 'light']);
const APPEARANCE_STORAGE_KEY = 'vogo-brand-appearance';
const BRAND_COLOR_STORAGE_KEY = 'vogo-brand-color';
const ICP_LOOKUP_URL = 'https://beian.miit.gov.cn/';

/** 当前租户生效的品牌；登录页布局用它显示标语和配图。 */
export const tenantBrand = ref<null | TenantPublicApi.Config>(null);

let builtInFavicon: null | string | undefined;

export function localizedSystemName(name: string): string {
  return name === BUILT_IN_SYSTEM_NAME ? $t('core.login.defaultSystemName') : name;
}

/**
 * 把租户生效的品牌和页脚信息应用到后台；租户没有设置的项恢复为内置值，切换租户时不会留下上一个租户的品牌。
 * 登录页上还会应用租户的默认外观；登录后外观跟账号走，租户的默认外观只作为账号没有设置外观时的默认值。
 */
export function applyTenantBrand(
  config: TenantPublicApi.Config,
  useDefaultAppearance = true,
): void {
  tenantBrand.value = config;
  const initial = preferencesManager.getInitialPreferences();
  const logo = config.logo || initial.logo.source;
  const theme = brandTheme(config.primaryColor, initial);
  updatePreferences({
    app: { name: localizedSystemName(config.systemName) || initial.app.name },
    // 登录页版权栏：版权所有方、当年年份和备案号，备案号链接到工信部备案查询。
    copyright: {
      companyName: localizedSystemName(config.copyrightOwner || config.systemName),
      companySiteLink: '',
      date: String(new Date().getFullYear()),
      enable: true,
      icp: config.icp,
      icpLink: config.icp ? ICP_LOOKUP_URL : '',
    },
    logo: { source: logo, sourceDark: config.logoDark || logo },
    ...(theme ? { theme } : {}),
  });
  applyFavicon(config.favicon);
  if (useDefaultAppearance) applyDefaultAppearance(config.tenantId, config.defaultAppearance);
}

/** 登录后按用户所在租户加载并应用品牌，返回是否加载成功；读取失败时保留当前品牌，不影响使用。 */
export async function loadTenantBrand(tenantId: string): Promise<boolean> {
  try {
    applyTenantBrand(await getTenantPublicConfigApi({ tenantId }), false);
    return true;
  } catch {
    // 品牌只影响展示，读取失败时沿用当前的品牌。
    return false;
  }
}

/** 租户设置的默认外观，账号没有设置外观时使用；租户品牌还没加载或取值无效时为空。 */
export function tenantDefaultAppearance(): ThemeModeType | undefined {
  const appearance = tenantBrand.value?.defaultAppearance as ThemeModeType | undefined;
  return appearance && APPEARANCES.has(appearance) ? appearance : undefined;
}

// 品牌主色：租户设置了就用品牌色；没设置时只撤掉之前由品牌应用、用户也没改过的颜色，用户自己选的颜色保留。
function brandTheme(
  primaryColor: string,
  initial: Preferences,
): Partial<Preferences['theme']> | undefined {
  if (primaryColor) {
    writeStorage(BRAND_COLOR_STORAGE_KEY, primaryColor);
    return { builtinType: 'custom', colorPrimary: primaryColor };
  }
  const applied = readStorage(BRAND_COLOR_STORAGE_KEY);
  if (!applied) return undefined;
  removeStorage(BRAND_COLOR_STORAGE_KEY);
  if (preferences.theme.colorPrimary !== applied) return undefined;
  return { builtinType: initial.theme.builtinType, colorPrimary: initial.theme.colorPrimary };
}

function readStorage(key: string): null | string {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    // 本地记录只用于判断颜色是否由品牌应用，写入失败时不影响品牌生效。
  }
}

function removeStorage(key: string): void {
  try {
    localStorage.removeItem(key);
  } catch {
    // 同上。
  }
}

function applyFavicon(favicon: string): void {
  const link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
  if (!link) return;
  if (builtInFavicon === undefined) builtInFavicon = link.getAttribute('href');
  const href = favicon || builtInFavicon;
  if (href) link.setAttribute('href', href);
}

// 登录页上，默认外观只在租户设置了新的默认外观时应用一次，之后以本浏览器上次显示的外观为准；本地记录读写失败时不应用。
function applyDefaultAppearance(tenantId: string, appearance: string): void {
  if (!APPEARANCES.has(appearance as ThemeModeType)) return;
  const key = `${APPEARANCE_STORAGE_KEY}:${tenantId}`;
  try {
    if (localStorage.getItem(key) === appearance) return;
    localStorage.setItem(key, appearance);
  } catch {
    return;
  }
  updatePreferences({ theme: { mode: appearance as ThemeModeType } });
}
