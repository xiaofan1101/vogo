import { $t } from '#/locales';

/** 变更记录里的值；null 表示当时没有自定义，使用默认值或平台值。 */
export function configChangeValue(value: null | string): string {
  return value === null ? $t('system.texts.configNotCustomized') : value;
}
