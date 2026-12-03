import type { Preferences } from '@vben/preferences';
import type { DeepPartial } from '@vben/types';

import { watch } from 'vue';

import { changeLocale } from '@vben/locales';
import { preferences, preferencesManager, updatePreferences } from '@vben/preferences';

import { getAccountPreferencesApi, saveAccountPreferencesApi } from '#/api/core/preferences';

import { loadTenantBrand, tenantBrand, tenantDefaultAppearance } from './use-tenant-brand';

type PreferenceTree = Record<string, unknown>;

/**
 * 不跟账号走的项：登录页布局（登录前还不知道是哪个账号）、按屏幕宽度自动判断的移动端标记、
 * 由租户品牌决定的系统名称/版权/Logo，以及随手折叠侧边栏这类当前状态。
 */
const LOCAL_ONLY_PATHS = new Set([
  'app.authPageLayout',
  'app.isMobile',
  'app.name',
  'copyright',
  'logo',
  'sidebar.collapsed',
  'sidebar.extraCollapse',
]);
/** 租户设置了品牌主色时，主题色由品牌决定，不跟账号走。 */
const BRAND_COLOR_PATHS = new Set(['theme.builtinType', 'theme.colorPrimary']);
/** 拖动侧边栏宽度、输入水印文字时偏好会连续变化，停下 1 秒后再保存一次；每次保存都会记一条操作日志。 */
const SAVE_DELAY_MS = 1000;

let generation = 0;
let lastSaved = '';
let saveTimer: ReturnType<typeof setTimeout> | undefined;
let stopWatching: (() => void) | undefined;

function isTree(value: unknown): value is PreferenceTree {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T;
}

function isPrimitive(value: unknown): boolean {
  return ['boolean', 'number', 'string'].includes(typeof value);
}

/** 账号里保存的值与默认值类型一致才使用，挡住格式不对或已经不存在的项。 */
function sameKind(base: unknown, value: unknown): boolean {
  if (Array.isArray(base)) return Array.isArray(value) && value.every(isPrimitive);
  return typeof base === typeof value && !Array.isArray(value) && isTree(base) === isTree(value);
}

function isSynced(path: string): boolean {
  if (LOCAL_ONLY_PATHS.has(path)) return false;
  return !(tenantBrand.value?.primaryColor && BRAND_COLOR_PATHS.has(path));
}

function joinPath(prefix: string, key: string): string {
  return prefix ? `${prefix}.${key}` : key;
}

/** 账号没有设置的项使用的默认值：系统默认的偏好设置，外观换成租户设置的默认外观。 */
function accountBaseline(): PreferenceTree {
  const initial = preferencesManager.getInitialPreferences();
  const mode = tenantDefaultAppearance();
  return (mode
    ? { ...initial, theme: { ...initial.theme, mode } }
    : initial) as unknown as PreferenceTree;
}

/** 跟账号走的项里，与默认值不同的部分。 */
export function diffAccountPreferences(
  base: PreferenceTree,
  current: PreferenceTree,
  prefix = '',
): PreferenceTree {
  const out: PreferenceTree = {};
  for (const [key, baseValue] of Object.entries(base)) {
    const path = joinPath(prefix, key);
    const value = current[key];
    if (!isSynced(path) || value === undefined) continue;
    if (isTree(baseValue) && isTree(value)) {
      const nested = diffAccountPreferences(baseValue, value, path);
      if (Object.keys(nested).length > 0) out[key] = nested;
    } else if (JSON.stringify(baseValue) !== JSON.stringify(value)) {
      out[key] = clone(value);
    }
  }
  return out;
}

/** 跟账号走的全部项：账号保存了的用账号的值，其余用默认值。 */
export function overlayAccountPreferences(
  base: PreferenceTree,
  saved: PreferenceTree,
  prefix = '',
): PreferenceTree {
  const out: PreferenceTree = {};
  for (const [key, baseValue] of Object.entries(base)) {
    const path = joinPath(prefix, key);
    if (!isSynced(path)) continue;
    const value = saved[key];
    if (isTree(baseValue)) {
      out[key] = overlayAccountPreferences(baseValue, isTree(value) ? value : {}, path);
    } else {
      out[key] = clone(value !== undefined && sameKind(baseValue, value) ? value : baseValue);
    }
  }
  return out;
}

function savedLocale(saved: PreferenceTree): string | undefined {
  const locale = isTree(saved.app) ? saved.app.locale : undefined;
  return typeof locale === 'string' && locale ? locale : undefined;
}

/**
 * 应用账号的偏好设置。语言单独切换（要先加载语言包）：账号没有保存语言时保留当前语言，
 * 例如登录页上选的语言，之后随其他改动一起存进账号。
 */
async function applyAccountPreferences(base: PreferenceTree, saved: PreferenceTree) {
  const { app, ...rest } = overlayAccountPreferences(base, saved);
  const { locale: _locale, ...appWithoutLocale } = app as PreferenceTree;
  updatePreferences({ ...rest, app: appWithoutLocale } as DeepPartial<Preferences>);
  const locale = savedLocale(saved);
  if (locale && locale !== preferences.app.locale) {
    await changeLocale(locale).catch(() => false);
  }
}

async function persist(json: string) {
  if (json === lastSaved) return;
  try {
    await saveAccountPreferencesApi(JSON.parse(json) as PreferenceTree);
    lastSaved = json;
  } catch {
    // 请求层已经提示了失败原因；lastSaved 不变，下次改动时连同这次的改动一起保存。
  }
}

function startSaving(savedJson: string) {
  lastSaved = savedJson;
  stopWatching = watch(
    () =>
      JSON.stringify(
        diffAccountPreferences(accountBaseline(), preferences as unknown as PreferenceTree),
      ),
    (json) => {
      if (saveTimer) clearTimeout(saveTimer);
      saveTimer = setTimeout(() => void persist(json), SAVE_DELAY_MS);
    },
    { immediate: true },
  );
}

/** 停止把偏好设置保存到账号（退出登录时），还没保存的改动不再保存。 */
export function stopAccountPreferences(): void {
  generation += 1;
  stopWatching?.();
  stopWatching = undefined;
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = undefined;
}

/**
 * 登录后让偏好设置跟账号走：先应用租户品牌（默认外观、品牌主色等账号没设置时的默认值），
 * 再应用账号保存的偏好设置，之后的改动自动保存到账号。
 * 读取账号的偏好设置失败时沿用本浏览器上次的设置；它或租户品牌读取失败时都不保存，免得按不完整的默认值覆盖账号里的设置。
 */
export async function loadAccountPreferences(tenantId?: string): Promise<void> {
  stopAccountPreferences();
  const current = generation;
  const brandLoaded = tenantId ? await loadTenantBrand(tenantId) : true;
  let saved: PreferenceTree;
  try {
    saved = (await getAccountPreferencesApi()).preferences ?? {};
  } catch {
    return;
  }
  if (current !== generation) return;
  const base = accountBaseline();
  await applyAccountPreferences(base, saved);
  if (current !== generation || !brandLoaded) return;
  startSaving(JSON.stringify(diffAccountPreferences(base, overlayAccountPreferences(base, saved))));
}
