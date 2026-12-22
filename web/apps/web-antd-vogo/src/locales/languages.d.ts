import type { AppLocale } from './index';

import '@vben-core/typings';

declare module '@vben-core/typings' {
  // 按应用登记的语言扩展 SupportedLanguagesType，偏好、语言切换等处的类型随之包含新语言。
  // oxlint-disable-next-line typescript/no-empty-object-type
  interface SupportedLanguages extends Record<AppLocale, string> {}
}
