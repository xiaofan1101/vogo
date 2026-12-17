import { $t } from '#/locales';

const widths = { 1: 90, 2: 140, 3: 180, more: 200, business: 240 } as const;

/** 按整列最大展示量预留宽度，不因换页、行状态或按钮权限变化而跳动。 */
export function createActionColumn(layout: keyof typeof widths, width: number = widths[layout]) {
  return { fixed: 'right' as const, key: 'action', title: $t('common.actions'), width };
}
