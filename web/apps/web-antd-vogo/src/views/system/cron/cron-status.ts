import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';

/** 执行状态与日志一致：0 运行中、1 成功、2 失败、3 排队、4 已取消、5 结果未知。 */
const EXECUTION_STATUSES = [
  { color: 'blue', labelKey: 'system.texts.running', value: 0 },
  { color: 'green', labelKey: 'system.texts.succeeded', value: 1 },
  { color: 'red', labelKey: 'system.texts.failed', value: 2 },
  { color: 'blue', labelKey: 'system.texts.cronQueued', value: 3 },
  { color: 'default', labelKey: 'system.texts.cronCancelled', value: 4 },
  { color: 'orange', labelKey: 'system.texts.cronUnknown', value: 5 },
] as const;

export const CRON_EXECUTION_STATUS_VALUES = EXECUTION_STATUSES.map((item) => item.value);

export function cronExecutionStatus(status: number): { color: string; labelKey: string } {
  const found = EXECUTION_STATUSES.find((item) => item.value === status) ?? EXECUTION_STATUSES[5];
  return { color: found.color, labelKey: found.labelKey };
}

/** 调用目标的显示名称：「界面语言的名称（函数名）」，括号按界面语言。 */
export function cronHandlerLabel(name: string) {
  return withNote($t(`system.texts.cronHandlers.${name}`), name);
}
