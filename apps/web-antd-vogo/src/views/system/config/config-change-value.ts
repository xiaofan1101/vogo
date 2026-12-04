import { $t } from '#/locales';

/**
 * 变更记录里的值；null 表示当时没有自定义，使用默认值或平台值。
 * 密文配置不记内容，只显示是否设置。
 */
export function configChangeValue(value: null | string, secret = false): string {
  if (secret) {
    return $t(value === null ? 'system.texts.secretNotSet' : 'system.texts.secretConfigured');
  }
  return value === null ? $t('system.texts.configNotCustomized') : value;
}
