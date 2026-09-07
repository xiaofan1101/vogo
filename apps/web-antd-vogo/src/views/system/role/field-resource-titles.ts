import type { RoleApi } from '#/api/system/role';
import type navigation from '#/locales/langs/en-US/navigation.json';

import { preferences } from '@vben/preferences';

import { localizeBuiltInMenuTitle } from '#/utils/navigation';

// A resource can be used by several pages, so operation permissions alone do not
// identify its owning page. These bindings affect labels only, never authorization.
const resourcePages: Record<string, [keyof typeof navigation, subresource?: true]> = {
  'system:user': ['UserManagement'],
  'system:role': ['RoleManagement'],
  'system:menu': ['MenuManagement'],
  'system:dept': ['DeptManagement'],
  'system:post': ['PostManagement'],
  'system:notice': ['NoticeManagement'],
  'system:dict-type': ['DictManagement', true],
  'system:dict-data': ['DictManagement', true],
  'system:config': ['ConfigManagement'],
  'system:app-config': ['AppConfigManagement'],
  'system:attachment': ['AttachmentManagement'],
  'system:export-task': ['ExportTaskManagement'],
  'system:cron': ['CronManagement'],
  'system:cron-log': ['CronManagement', true],
  'member:tenant-member': ['TenantMemberList'],
  'member:group': ['TenantMemberGroup'],
  'member:menu': ['TenantMemberMenu'],
  'member:level': ['TenantMemberLevel'],
  'member:notice': ['TenantMemberNotice'],
  'member:login-log': ['TenantMemberLoginLog'],
  'member:points-log': ['TenantMemberPointsLog'],
  'member:balance-log': ['TenantMemberBalanceLog'],
  'member:checkin': ['TenantMemberCheckin'],
  'cms:article': ['CmsArticle'],
  'cms:doc': ['CmsDocument'],
  'cms:category': ['CmsCategory'],
  'cms:doc-category': ['CmsDocument', true],
  'cms:block': ['CmsBlock'],
  'cms:page': ['CmsPage'],
  'config-center:app': ['ConfigCenterConfig', true],
  'config-center:environment': ['ConfigCenterConfig', true],
  'config-center:cluster': ['ConfigCenterConfig', true],
  'config-center:namespace': ['ConfigCenterConfig', true],
  'config-center:link': ['ConfigCenterConfig', true],
  'config-center:item': ['ConfigCenterConfig', true],
  'config-center:release': ['ConfigCenterRelease'],
  'config-center:access': ['ConfigCenterAccess', true],
  'config-center:instance': ['ConfigCenterAccess', true],
  'agent-manager:environment': ['AgentRuntimeEnvironments'],
  'agent-manager:configuration': ['AgentConfiguration'],
  'agent-manager:node': ['AgentNodes'],
  'agent-manager:ca': ['AgentConfiguration', true],
  'agent-manager:diagnostic': ['AgentDiagnostics'],
  'job-center:job': ['JobCenterJobs'],
  'job-center:execution': ['JobCenterExecutions'],
  'job-center:log': ['JobCenterExecutions', true],
  'job-center:alert': ['JobCenterAlerts'],
  'job-center:alert-event': ['JobCenterAlerts', true],
  'monitor:oper-log': ['OperLogManagement'],
  'monitor:login-log': ['LoginLogManagement'],
  'monitor:server': ['ServerMonitor'],
  'monitor:request': ['MonitorRequest'],
  'monitor:alert-rule': ['MonitorAlertRule'],
  'monitor:alert-incident': ['MonitorAlertIncident'],
  'sms:template': ['SmsTemplate'],
  'sms:variable': ['SmsVariable'],
  'sms:log': ['SmsLog'],
  'platform:audit': ['PlatformAudit'],
  'dev:gen': ['CodeGenerator'],
  tenant: ['TenantList'],
  'tenant:backup': ['TenantBackup'],
  'tenant:package': ['TenantPackage'],
  'tenant:quota': ['TenantList', true],
  'tenant:contract': ['TenantCommerce', true],
  'tenant:invoice': ['TenantCommerce', true],
  'tenant:order': ['TenantCommerce', true],
  'tenant:payment': ['TenantCommerce', true],
  'tenant:reconcile': ['TenantCommerce', true],
  'tenant:refund': ['TenantCommerce', true],
  'tenant:subscription': ['TenantCommerce', true],
};

export function fieldItemName(item: { name: string; nameEn?: string }) {
  return preferences.app.locale === 'en-US' && item.nameEn ? item.nameEn : item.name;
}

export function fieldResourceTitle(
  resource: RoleApi.FieldPermissionResource,
  menus: RoleApi.PermissionMenu[] = [],
) {
  const binding = resourcePages[resource.code];
  const name = fieldItemName(resource);
  if (!binding) return name;
  const [menuName, subresource] = binding;
  const menu = menus.find((item) => item.type === 2 && item.name === menuName);
  const title = localizeBuiltInMenuTitle(menu || { name: menuName });
  return subresource && title !== name ? `${title} / ${name}` : title;
}

export function fieldChangeTitle(
  key: string,
  resources: RoleApi.FieldPermissionResource[],
  menus: RoleApi.PermissionMenu[] = [],
) {
  for (const resource of resources) {
    const field = resource.fields.find((item) => `${resource.code}.${item.code}` === key);
    if (field) return `${fieldResourceTitle(resource, menus)} · ${fieldItemName(field)}`;
  }
}
