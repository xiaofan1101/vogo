/** 常用的执行频率；生成的表达式带秒字段，与服务端解析规则一致。 */
export type CronRuleKind = 'daily' | 'everyMinutes' | 'hourly' | 'monthly' | 'weekly';

export interface CronRule {
  kind: CronRuleKind;
  /** 每隔多少分钟（everyMinutes） */
  minutes: number;
  minute: number;
  hour: number;
  /** 0 为周日，1–6 为周一到周六（weekly） */
  weekday: number;
  /** 每月几号（monthly） */
  day: number;
}

export const DEFAULT_CRON_RULE: CronRule = {
  day: 1,
  hour: 2,
  kind: 'daily',
  minute: 0,
  minutes: 5,
  weekday: 1,
};

export const CRON_RULE_KINDS: CronRuleKind[] = [
  'everyMinutes',
  'hourly',
  'daily',
  'weekly',
  'monthly',
];

export function buildCronExpression(rule: CronRule): string {
  switch (rule.kind) {
    case 'everyMinutes': {
      return `0 */${rule.minutes} * * * *`;
    }
    case 'hourly': {
      return `0 ${rule.minute} * * * *`;
    }
    case 'monthly': {
      return `0 ${rule.minute} ${rule.hour} ${rule.day} * *`;
    }
    case 'weekly': {
      return `0 ${rule.minute} ${rule.hour} * * ${rule.weekday}`;
    }
    default: {
      return `0 ${rule.minute} ${rule.hour} * * *`;
    }
  }
}
