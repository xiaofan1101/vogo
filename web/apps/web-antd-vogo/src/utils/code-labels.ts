import type { AlertChannel } from '#/api/job-center';

import { $t, $te } from '#/locales';

// 几个页面共用的代码名称：列表和筛选条件显示同一个名称。回收站的名称由后端给出（recyclecatalog 的 CodeNames），用词相同。
// 没有登记名称的代码原样显示。

const SMS_PROVIDER_LABEL_KEYS: Partial<Record<string, string>> = {
  aliyun: 'notification-center.smsProviderAliyun',
  http: 'notification-center.smsProviderHttp',
  tencent: 'notification-center.smsProviderTencent',
};

export function smsProviderLabel(provider: string): string {
  const key = SMS_PROVIDER_LABEL_KEYS[provider];
  return key ? $t(key) : provider;
}

/** 云厂商的对象存储显示时带上厂商名，其余显示驱动编码的大写。 */
const VENDOR_LABEL_KEYS: Partial<Record<string, string>> = {
  cos: 'system.texts.storageDriverCos',
  oss: 'system.texts.storageDriverOss',
  us3: 'system.texts.storageDriverUs3',
};

export function storageDriverLabel(driver: string): string {
  const key = VENDOR_LABEL_KEYS[driver];
  return key ? $t(key) : driver.toUpperCase();
}

// 文案 key 不能含点，否则会被当成嵌套路径。
export function alertMetricLabel(metric: string): string {
  const key = `operations.alert.metrics.${metric.replaceAll('.', '_')}`;
  return $te(key) ? $t(key) : metric;
}

/** 告警渠道的选项和名称：任务告警和系统监控告警的规则表单、规则列表、投递记录共用这一份。 */
export function alertChannelOptions(): { label: string; value: AlertChannel }[] {
  return [
    { label: $t('notification-center.inbox'), value: 'inbox' },
    { label: $t('notification-center.email'), value: 'email' },
    { label: 'Webhook', value: 'webhook' },
    { label: $t('bot.channel'), value: 'bot' },
  ];
}

export function alertChannelLabel(channel: string): string {
  return alertChannelOptions().find((option) => option.value === channel)?.label ?? channel;
}

/** Agent 类型的名称是产品名，各语言写法相同。 */
export function agentTypeLabel(agentType: string): string {
  return agentType === 'task' ? 'Task Agent' : agentType;
}
