export type { SupportedLanguagesType } from '@vben-core/typings';

export type LocaleMessages = Record<string, unknown>;
export type ImportLocaleFn = () => Promise<{ default: LocaleMessages }>;
export type LoadMessageFn = (
  lang: string,
) => Promise<LocaleMessages | undefined>;
export type ResourceLoader<T = unknown> = () => Promise<T>;

export interface LocaleUpdate {
  apply(): void;
  restore(): void;
}

export interface LocaleAdapter<T = unknown> {
  prepare(load: ResourceLoader<T>, lang: string): Promise<() => LocaleUpdate>;
}

export interface LocaleDefinition {
  label: string;
  resources?: Record<string, ResourceLoader>;
}

export interface LocaleSetupOptions {
  adapters?: Record<string, LocaleAdapter>;
  defaultLocale?: string;
  fallbackLocale?: string;
  initialLocale?: string;
  languages?: Record<string, LocaleDefinition>;
  loadMessages?: LoadMessageFn;
  /**
   * 缺少翻译时是否回退到回退链上的其他语言，默认 true。
   * 设为 false 时缺失的 key 原样显示，便于发现漏译；组件库资源仍按回退链加载。
   */
  messageFallback?: boolean;
  missingWarn?: boolean;
  onLocaleChanged?: (locale: string) => Promise<void> | void;
}
