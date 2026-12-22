import { $t } from '#/locales';
import {
  agentTypeLabel,
  alertChannelLabel,
  alertMetricLabel,
  storageDriverLabel,
} from '#/utils/code-labels';
import { LIST_WIDTH } from '#/utils/list-column-width';

const fields: Record<string, string[]> = {
  'system:dict-type': ['name', 'type'],
  'system:dict-data': ['dict_type', 'label'],
  'system:notice': ['title'],
  'member:notice': ['title'],
  'member:level': ['name', 'code'],
  'member:tenant-member': ['username'],
  'cms:article': ['title', 'slug'],
  'cms:doc-category': ['name', 'slug'],
  'cms:doc': ['title', 'slug'],
  'sms:template': ['code', 'name'],
  'system:cron': ['name', 'group_name', 'invoke_target'],
  'monitor:alert-rule': ['name', 'metric'],
  'dev:gen': ['table_name', 'module_name'],
  'agent-manager:environment': ['code', 'name'],
  'agent-manager:configuration': ['agent_type', 'route_strategy'],
  'agent-manager:node': ['agent_id', 'name', 'agent_type'],
  'agent-manager:ca': ['name', 'fingerprint'],
  'agent-manager:certificate': ['fingerprint', 'serial_number'],
  'agent-manager:enrollment': ['status'],
  'job-center:job': ['code', 'name'],
  'job-center:dependency': ['condition'],
  'job-center:alert': ['name', 'channel'],
  'system:attachment': ['name', 'ext', 'driver'],
  tenant: ['name'],
  'tenant:package': ['name', 'code'],
  'tenant:order': ['order_no', 'subject', 'tenant_id'],
  'tenant:contract': ['name', 'tenant_id'],
  'tenant:invoice': ['title', 'invoice_no', 'tenant_id'],
};

// 回收站的列名来自资源配置，生成的资源也要有可拖动的初始列宽。
const fieldWidths = new Map<string, number>([
  ['driver', 130],
  ['email', LIST_WIDTH.email],
  ['ext', 100],
  ['fingerprint', 280],
  ['invoice_no', LIST_WIDTH.invoiceNo],
  ['invoke_target', 320],
  ['key', 250],
  ['name', LIST_WIDTH.name],
  ['order_no', LIST_WIDTH.orderNo],
  ['real_name', LIST_WIDTH.personName],
  ['status', LIST_WIDTH.status],
  ['subject', 260],
  ['title', 260],
  ['username', LIST_WIDTH.username],
]);

// 存代码的列显示名称，和各自列表里的写法一致；其余列原样显示。
const valueLabels: Record<string, (value: string) => string> = {
  'agent-manager:configuration.agent_type': agentTypeLabel,
  'agent-manager:configuration.route_strategy': (value) => $t(`task-center.options.route.${value}`),
  'agent-manager:node.agent_type': agentTypeLabel,
  'job-center:alert.channel': alertChannelLabel,
  'job-center:dependency.condition': (value) => $t(`task-center.options.dependency.${value}`),
  'monitor:alert-rule.metric': alertMetricLabel,
  'system:attachment.driver': storageDriverLabel,
};

export function deletedFieldText(resource: string, key: string, value: string) {
  const label = valueLabels[`${resource}.${key}`];
  return label && value ? label(value) : value;
}

export function deletedFieldWidth(key: string) {
  if (key === 'id' || key.endsWith('_id')) return LIST_WIDTH.id;
  return fieldWidths.get(key) ?? 180;
}

export function deletedResourceFields(resource: string) {
  return (fields[resource] ?? []).map((key) => ({ key, title: $t(`deleted-data.fields.${key}`) }));
}
