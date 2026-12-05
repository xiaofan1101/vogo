import { $t } from '#/locales';

/** 按界面语言连接一组文字：中文用「、」，英文用「, 」。 */
export function joinList(items: readonly string[]): string {
  return items.join($t('core.list.separator'));
}
