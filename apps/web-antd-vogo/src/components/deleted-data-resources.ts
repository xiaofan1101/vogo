import { $t } from '#/locales';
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
  'config-center:app': ['app_id', 'name'],
  'config-center:environment': ['code', 'name'],
  'config-center:cluster': ['code', 'name'],
  'config-center:namespace': ['name', 'format'],
  'config-center:link': ['namespace_name'],
  'config-center:item': ['key', 'value_type'],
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

export function deletedFieldWidth(key: string) {
  if (key === 'id' || key.endsWith('_id')) return LIST_WIDTH.id;
  return fieldWidths.get(key) ?? 180;
}

export function deletedResourceFields(resource: string) {
  return (fields[resource] ?? []).map((key) => ({ key, title: $t(`deleted-data.fields.${key}`) }));
}
