import type { RoleApi } from '#/api/system/role';

// A resource can be used by several pages, so operation permissions alone do not
// identify its owning page. These bindings affect labels only, never authorization.
const resourcePages: Record<string, [menuName: string, subresource?: true]> = {
  'system:user': ['UserManagement'],
  'system:role': ['RoleManagement'],
  'system:menu': ['MenuManagement'],
  'system:dept': ['DeptManagement'],
  'system:post': ['PostManagement'],
  'system:notice': ['NoticeManagement'],
  'system:dict-type': ['DictManagement', true],
  'system:dict-data': ['DictManagement', true],
  'system:attachment': ['AttachmentManagement'],
  'system:gallery': ['GalleryManagement'],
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
  'cms:doc-category': ['CmsDocument', true],
  'config-center:app': ['ConfigCenterConfig', true],
  'config-center:environment': ['ConfigCenterConfig', true],
  'config-center:cluster': ['ConfigCenterConfig', true],
  'config-center:namespace': ['ConfigCenterConfig', true],
  'config-center:link': ['ConfigCenterConfig', true],
  'config-center:item': ['ConfigCenterConfig', true],
  'config-center:release': ['ConfigCenterRelease'],
  'config-center:instance': ['ConfigCenterInstances', true],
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
  'sms:log': ['SmsLog'],
  'platform:audit': ['PlatformAudit'],
  'dev:gen': ['CodeGenerator'],
  tenant: ['TenantList'],
  'tenant:backup': ['TenantBackup'],
  'tenant:package': ['TenantPackage'],
  'tenant:contract': ['TenantCommerce', true],
  'tenant:invoice': ['TenantCommerce', true],
  'tenant:order': ['TenantCommerce', true],
  'tenant:payment': ['TenantCommerce', true],
  'tenant:refund': ['TenantCommerce', true],
};

export function fieldResourceTitle(
  resource: RoleApi.FieldPermissionResource,
  menus: RoleApi.PermissionMenu[] = [],
) {
  const binding = resourcePages[resource.code];
  const name = resource.name;
  if (!binding) return name;
  const [menuName, subresource] = binding;
  const menu = menus.find((item) => item.type === 2 && item.name === menuName);
  // 菜单标题由后端按界面语言翻译好返回；找不到页面菜单时用字段资源自己的名称。
  const title = menu?.title || name;
  return subresource && title !== name ? `${title} / ${name}` : title;
}

export function fieldChangeTitle(
  key: string,
  resources: RoleApi.FieldPermissionResource[],
  menus: RoleApi.PermissionMenu[] = [],
) {
  for (const resource of resources) {
    const field = resource.fields.find((item) => `${resource.code}.${item.code}` === key);
    if (field) return `${fieldResourceTitle(resource, menus)} · ${field.name}`;
  }
}
