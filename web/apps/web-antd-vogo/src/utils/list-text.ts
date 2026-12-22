import { $t } from '#/locales';

/** 按界面语言连接一组文字：中文用「、」，英文用「, 」。 */
export function joinList(items: readonly string[]): string {
  return items.join($t('core.list.separator'));
}

/** 标签加冒号，值另外显示时用：中文用「：」，英文用「:」。 */
export function labelText(label: string): string {
  return $t('core.text.label', { label });
}

/** 「标签：值」：中文用「：」，英文用「: 」。 */
export function labelValue(label: string, value: number | string): string {
  return $t('core.text.labelValue', { label, value });
}

/** 「文字（补充）」：中文用全角括号，英文用「 (…)」。 */
export function withNote(text: string, note: number | string): string {
  return $t('core.text.withNote', { note, text });
}
