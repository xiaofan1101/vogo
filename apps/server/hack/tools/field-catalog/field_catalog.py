"""Build reviewed field contracts from the API artifact and explicit resource ownership.

No database connection; the generated catalog is committed and checked in CI.
Runtime never scans database tables or discovers authorizable routes dynamically.
"""
import argparse
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[5]
SERVER = ROOT / 'apps/server'
SPEC = json.loads((ROOT / 'apps/server/internal/router/admin-openapi.json').read_text())
SCHEMAS = SPEC['components']['schemas']
# Resource ownership is explicit; relationship/internal tables have a separate inventory.
TABLES = {
 'system:user':'admin_user','system:role':'admin_role','system:menu':'admin_menu','system:dept':'admin_dept','system:post':'admin_post','system:notice':'admin_notice','system:dict-type':'sys_dict_type','system:dict-data':'sys_dict_data','system:attachment':'sys_attachment','system:gallery':'sys_gallery_image','system:export-task':'sys_export_task','system:cron':'sys_cron','system:cron-log':'sys_cron_log',
 'member:tenant-member':'tenant_member','member:group':'tenant_member_group','member:menu':'tenant_member_menu','member:level':'tenant_member_level','member:notice':'tenant_member_notice','member:login-log':'tenant_member_login_log','member:points-log':'tenant_member_points_log','member:balance-log':'tenant_member_balance_log','member:checkin':'tenant_member_checkin',
 'cms:article':'cms_article','cms:doc':'cms_article','cms:doc-category':'cms_category',
 'config-center:app':'config_app','config-center:environment':'config_environment','config-center:cluster':'config_cluster','config-center:namespace':'config_namespace','config-center:link':'config_namespace_link','config-center:item':'config_item','config-center:release':'config_release','config-center:instance':'config_instance',
 'agent-manager:environment':'agent_runtime_environment','agent-manager:configuration':'agent_configuration','agent-manager:enrollment':'agent_enrollment_ticket','agent-manager:node':'agent_node','agent-manager:ca':'agent_certificate_authority','agent-manager:certificate':'agent_node_certificate','agent-manager:diagnostic':'agent_diagnostic_sample',
 'job-center:job':'job_definition','job-center:execution':'job_execution','job-center:shard':'job_execution_shard','job-center:attempt':'job_execution_attempt','job-center:log':'job_log_chunk','job-center:alert':'job_alert_rule','job-center:alert-event':'job_alert_event',
 'security:oper-log':'sys_log','security:login-log':'sys_login_log','monitor:server':'monitor_host_sample','monitor:request':'monitor_request_bucket','monitor:alert-rule':'monitor_alert_rule','monitor:alert-incident':'monitor_alert_incident','monitor:alert-delivery':'monitor_alert_delivery',
 'sms:template':'sms_template','sms:log':'sms_send_log','dev:gen':'gen_codes',
 'tenant':'tenant','tenant:backup':'tenant_backup_record','tenant:contract':'tenant_contract','tenant:invoice':'tenant_invoice','tenant:order':'tenant_order','tenant:package':'tenant_package','tenant:payment':'tenant_payment','tenant:refund':'tenant_refund','tenant:renew-record':'tenant_renewal_record',
}
ASSOCIATIONS = {'admin_role_menu':'system:role','admin_role_dept':'system:role','admin_user_role':'system:user','admin_user_data_scope':'system:user','tenant_member_group_menu':'member:group','job_dependency':'job-center:job','admin_notice_recipient':'system:notice','tenant_member_notice_recipient':'member:notice'}
INTERNAL = {'log_forward_target','log_forward_cursor','sys_storage_config','sys_storage_migration','sys_config','sys_config_change','admin_employee','admin_employee_department','platform_member_oauth_app','platform_member_oauth_app_tenant','platform_member_oauth_grant','tenant_member_oauth_provider','tenant_member_identity','tenant_member_oauth_flow','tenant_member_identity_event','tenant_member_oauth_revoke_task','tenant_member_qr_session','tenant_member_phone_identity','tenant_member_sms_challenge','tenant_member_operation_grant','admin_identity_source','admin_external_identity','admin_identity_org_unit','admin_identity_mapping','admin_identity_role_grant','admin_identity_sync_run','admin_identity_sync_item','admin_identity_ticket','flow_definition','flow_version','flow_definition_role','flow_instance','flow_task','flow_event','flow_delegation','notification_channel','notification_message_template','notification_delivery','open_api_access_locator','open_api_registration','open_api_token','open_api_app','open_api_developer','open_api_call_log','open_api_usage_daily','server_node','agent_identity_locator','auth_session_version','sys_attachment_delete_queue','sys_attachment_chunk_upload','sys_attachment_chunk_part','diagnostic_capture','diagnostic_capture_chunk','tenant_provision','tenant_member_restore','tenant_restore','tenant_maintenance','platform_maintenance'}
READONLY_TABLES = {'sys_cron_log','sys_log','sys_login_log','monitor_host_sample','monitor_request_bucket','monitor_alert_delivery','tenant_member_login_log','tenant_member_points_log','tenant_member_balance_log','tenant_member_checkin','config_release','config_instance','agent_diagnostic_sample','job_execution','job_execution_shard','job_execution_attempt','job_log_chunk','job_alert_event','tenant_payment','sms_send_log','tenant_renewal_record'}
# Modules emitted by the code generator (internal/service/devtool) are registered by the generator itself:
# resource code -> table and business-facing names. Their list-filter entry uses the resource code as its key.
GENERATED_FILE=Path(__file__).resolve().parent/'generated-resources.json'
GENERATED=json.loads(GENERATED_FILE.read_text()) if GENERATED_FILE.exists() else {}
for code,info in GENERATED.items():
 if code in TABLES:raise ValueError('generated resource '+code+' duplicates a reviewed resource')
 TABLES[code]=info['table']
# Route owners that differ from their operation permission family.
OVERRIDES = {
 '/admin/login-log/alerts':'security:login-log','/admin/member/login-log/alerts':'member:login-log',
 '/admin/agent-manager/nodes':'agent-manager:node','/admin/agent-manager/environments':'agent-manager:environment','/admin/agent-manager/certificate-authorities':'agent-manager:ca',
 '/admin/job-center/environments/options':'agent-manager:environment','/admin/job-center/jobs':'job-center:job','/admin/job-center/alert-events':'job-center:alert-event','/admin/member/level':'member:level','/admin/platform/agent-manager/tenants/options':'tenant',
 '/admin/agent-manager/connections':'agent-manager:node','/admin/config-center/search':'config-center:item','/admin/job-center/agent-configurations':'agent-manager:configuration','/admin/member/balance-log':'member:balance-log','/admin/monitor/alert-incidents':'monitor:alert-incident','/admin/monitor/hosts/trend':'monitor:server','/admin/monitor/alert-rules/silence':'monitor:alert-rule','/admin/notice/inbox':'system:notice','/admin/platform/backup/list':'tenant:backup',
 '/admin/cron/log':'system:cron-log','/admin/cron/log-list':'system:cron-log',
 '/admin/config-center/apps':'config-center:app','/admin/config-center/environments':'config-center:environment','/admin/config-center/clusters':'config-center:cluster','/admin/config-center/namespaces':'config-center:namespace','/admin/config-center/namespace-links':'config-center:link','/admin/config-center/public-namespaces':'config-center:namespace',
 '/admin/job-center/alerts/events':'job-center:alert-event','/admin/job-center/executions/logs':'job-center:log','/admin/job-center/configurations':'agent-manager:configuration',
 '/admin/member/balance/log':'member:balance-log', '/admin/member/balance/adjust':'member:tenant-member', '/admin/member/points/adjust':'member:tenant-member',
 '/admin/platform/commerce/order':'tenant:order','/admin/platform/commerce/payment':'tenant:payment','/admin/platform/commerce/refund':'tenant:refund','/admin/platform/commerce/invoice':'tenant:invoice','/admin/platform/commerce/contract':'tenant:contract',
 '/admin/export-task':'system:export-task','/admin/cms/doc/category':'cms:doc-category','/admin/monitor/alerts':'monitor:alert-incident',
}
# These are dedicated authority/protocol tools, not ordinary data fields.
EXCLUDED_PREFIXES = ['/admin/oper-log/modules','/admin/dept/members','/admin/dept/member-primary','/admin/dept/member-associate','/admin/role/members/','/admin/reference/options','/admin/dict-data/options','/admin/config/settings','/admin/attachment/usage','/admin/attachment/references','/admin/attachment/chunk/','/admin/storage-config/','/admin/cron/handlers','/admin/cron/preview','/admin/cron/log/confirm','/admin/member/oauth/','/admin/member/sms-login/','/admin/identity-source/','/admin/flow-center/','/admin/notification-center/','/admin/open-api/','/admin/role/workspace','/admin/role/scope-preview','/admin/platform/backup/download','/admin/platform/backup/export','/admin/platform/backup/restore','/admin/auth/','/admin/user/info','/admin/user/change-password','/admin/user/preferences','/admin/menu/all','/admin/deleted-data/','/admin/system/migration','/admin/migration/','/admin/queue/','/admin/storage/','/admin/monitor/overview','/admin/monitor/server','/admin/online/','/admin/dashboard/']
EXCLUDED_PREFIXES += ['/admin/platform/tenant/admins','/admin/platform/tenant/admin-password/','/admin/platform/tenant/provision/','/admin/platform/tenant/purged/','/admin/lock-screen/','/admin/platform/agent-manager/gateway-certificate','/admin/platform/commerce/payment/config','/admin/platform/commerce/payment/channel-list','/admin/monitor/alert-rules/test-channel']
STRUCTURAL = {'canReorder','reused','id','ids','tenantId','page','pageSize','total','totalCapped','confirmRequired','confirmed','items','item','children','records','record','detail','data','success','message','resource','resources','targetTenantId','revision','version','catalogVersion','expectedVersion','expectedDraftVersion','draftVersion','keepSecret','keepReceivers','activation','arch','os','validityMinutes','replace','reset','removeMissing','deleteBatchId','deleteParentId','isBuiltin','isPlatformSuperAdmin','hasChildren','parentId','pid','treePath','level','enabledActions','searchableFields','effectiveStatus','validityState','retainedPerNamespace','editable','tenantBaseline'}
AUTHORITY = {'identitySourceId','localLoginEnabled','fieldPermissions','menuIds','roleIds','deptScopeIds','deptIds','dataScope','mustChangePassword','lockedUntil','isLocked','mfaEnabled'}
SECRET = {'password','passwordHash','secretHash','token','accessToken','refreshToken','privateKey','privateKeyCiphertext','apiTokenHash','sessionVersion','clientSecret','secretKey','apiKey','secret','accessKeySecret','sealedPrivateKey','privateKeyPem','apiV3Key','appAuthToken','callbackSecret','alipayPublicKey','platformPublicKey','clientKey','clientCert'}
AUDIT = {'createdAt','updatedAt','deletedAt','createdBy','updatedBy','deletedBy','createdByName','updatedByName','deletedByName'}
# Transport parameters are not business field writes/queries.
# Operator confirmation belongs to the request, never to an editable resource.
CONTROL = {'originalIds','operatorCode','filters','keyword','query','search','sortBy','sortDirection','sortOrder','orderBy','order','limit','offset','cursor','format','strategy','force','action','mode','nameLike','targetEnvironmentId','sourceNamespaceId','file','confirm','requestId','operation','pendingOnly','waitSeconds','reprovision'}
COLUMN_ALIAS = {'emailVerified':'email_verified_at','enabled':'status','environmentId':'runtime_environment_id','avatarAttachmentId':'avatar_attachment_id','triggerType':'schedule_type','until':'silenced_until','draining':'drain_requested'}
FIELD_DEFAULTS = {('system:user','email'):'hidden',('system:user','phone'):'hidden'}
SENSITIVE = {'email','phone','realName','birthday','balance','points','address','registerIp','ip','clientIp','userAgent','requestBody','responseBody','content','payload','handlerParams','configurations','snapshot','diff','beforeData','afterData'}

def snake(s): return re.sub(r'(?<!^)(?=[A-Z])','_',s).lower()
def camel(s): return re.sub(r'_([a-z])', lambda m:m[1].upper(),s)
def english(s): return re.sub(r'(?<=[a-z0-9])(?=[A-Z])',' ',s).replace('_',' ').capitalize()
LABELS=json.loads((Path(__file__).resolve().parent/'field-policy-labels.json').read_text())
TABLEINFO={}
for filename in ['public.sql','shared.sql']:
 sql=(SERVER/'manifest/sql'/filename).read_text()
 comments={table+'.'+col:text for table,col,text in re.findall(r"""COMMENT ON COLUMN (?:public|shared)\."?([a-z_0-9]+)"?\."?([a-z_0-9]+)"? IS '((?:[^']|'')*)';""",sql)}
 names=dict(re.findall(r"COMMENT ON TABLE (?:public|shared)\.\"?([a-z_0-9]+)\"? IS '((?:[^']|'')*)';",sql))
 for match in re.finditer(r'CREATE TABLE (public|shared)\."?([a-z_0-9]+)"? \((.*?)\n\)(?: PARTITION BY LIST \(tenant_id\))?;',sql,re.S):
  schema,table,body=match.groups();columns={}
  for line in body.splitlines():
   col=re.match(r'    "?([a-z_][a-z_0-9]*)"? (.+?)(?:,)?$',line)
   if col and (line.startswith('    "') or col[1] not in {'constraint','check'}):columns[col[1]]={'type':col[2],'name':comments.get(f'{table}.{col[1]}','')}
  TABLEINFO[table]={'schema':schema,'name':names.get(table,table),'columns':columns}
missing_generated=sorted(code+' ('+info['table']+')' for code,info in GENERATED.items() if info['table'] not in TABLEINFO)
if missing_generated:raise SystemExit('Generated resources need their table in manifest/sql/shared.sql or public.sql: '+', '.join(missing_generated))
assert set(TABLEINFO)==set(TABLES.values())|set(ASSOCIATIONS)|INTERNAL, sorted(set(TABLEINFO)-(set(TABLES.values())|set(ASSOCIATIONS)|INTERNAL))

def resolve(schema):
 if '$ref' in schema:return resolve(SCHEMAS[schema['$ref'].rsplit('/',1)[-1]])
 if 'allOf' in schema:
  props={};base={}
  for part in schema['allOf']:
   p=resolve(part);props.update(p.get('properties',{}));base.update(p)
  base['properties']=props;return base
 return schema

def walk(schema,prefix='',seen=None):
 seen=set() if seen is None else seen
 if '$ref' in schema:
  ref=schema['$ref']
  if ref in seen:return []
  return walk(SCHEMAS[ref.rsplit('/',1)[-1]],prefix,seen|{ref})
 schema=resolve(schema)
 if schema.get('type')=='array':return walk(schema.get('items',{}),prefix+'[]',seen)
 props=schema.get('properties',{})
 if not props:return [(prefix,schema)] if prefix else []
 result=[]
 for key,prop in props.items():
  p=key if not prefix else prefix+'.'+key
  nested=resolve(prop)
  if 'properties' in nested or (nested.get('type')=='array' and ('properties' in resolve(nested.get('items',{})) or '$ref' in nested.get('items',{}))): result.extend(walk(prop,p,seen));continue
  # JSON objects/arrays are controlled as a business value; details cannot bypass it.
  result.append((p,nested))
 return result

RESOURCES={code:{'code':code,'name':TABLEINFO[table]['name'].removesuffix('表'),'nameEn':english(table),'module':code.split(':')[0],'table':table,'schema':TABLEINFO[table]['schema'],'hasTenant':'tenant_id' in TABLEINFO[table]['columns'],'fields':{},'permissions':[],'readOnly':table in READONLY_TABLES} for code,table in TABLES.items()}
RESOURCE_LABELS = {
 'system:user': ('后台用户', 'Admin users'), 'system:role': ('角色', 'Roles'),
 'system:menu': ('菜单', 'Menus'), 'system:dept': ('部门', 'Departments'),
 'system:post': ('岗位', 'Posts'), 'system:notice': ('发布通知', 'Publish notifications'),
 'system:dict-type': ('字典类型', 'Dictionary types'), 'system:dict-data': ('字典数据', 'Dictionary entries'),
 'system:attachment': ('文件附件', 'Attachments'), 'system:gallery': ('图库图片', 'Gallery images'), 'system:export-task': ('导出任务', 'Export tasks'),
 'system:cron': ('定时任务', 'Scheduled tasks'), 'system:cron-log': ('定时任务日志', 'Scheduled task logs'),
 'member:tenant-member': ('会员', 'Members'), 'member:group': ('会员分组', 'Member groups'),
 'member:menu': ('会员菜单', 'Member menus'), 'member:level': ('会员等级', 'Member levels'),
 'member:notice': ('会员通知', 'Member notices'), 'member:login-log': ('会员登录日志', 'Member login logs'),
 'member:points-log': ('积分流水', 'Points transactions'), 'member:balance-log': ('资金流水', 'Balance transactions'),
 'member:checkin': ('签到记录', 'Check-in records'),
 'cms:article': ('文章', 'Articles'), 'cms:doc': ('文档', 'Documents'),
 'cms:doc-category': ('文档分类', 'Document categories'),

 'config-center:app': ('配置应用', 'Configuration applications'),
 'config-center:environment': ('配置环境', 'Configuration environments'),
 'config-center:cluster': ('配置集群', 'Configuration clusters'),
 'config-center:namespace': ('命名空间', 'Namespaces'),
 'config-center:link': ('共享命名空间关联', 'Shared namespace links'),
 'config-center:item': ('配置项', 'Configuration items'),
 'config-center:release': ('配置发布', 'Configuration releases'),
 'config-center:instance': ('配置客户端', 'Configuration clients'),
 'agent-manager:environment': ('运行环境', 'Runtime environments'),
 'agent-manager:configuration': ('Agent 配置', 'Agent settings'),
 'agent-manager:enrollment': ('Agent 接入凭证', 'Agent enrollment credentials'),
 'agent-manager:node': ('Agent 节点', 'Agent nodes'),
 'agent-manager:ca': ('证书颁发机构', 'Certificate authorities'),
 'agent-manager:certificate': ('节点证书', 'Node certificates'),
 'agent-manager:diagnostic': ('性能诊断', 'Performance diagnostics'),
 'job-center:job': ('任务定义', 'Job definitions'), 'job-center:execution': ('执行记录', 'Executions'),
 'job-center:shard': ('执行分片', 'Execution shards'), 'job-center:attempt': ('执行尝试', 'Execution attempts'),
 'job-center:log': ('执行日志', 'Execution logs'), 'job-center:alert': ('任务告警规则', 'Job alert rules'),
 'job-center:alert-event': ('任务告警记录', 'Job alert records'),
 'security:oper-log': ('操作日志', 'Operation logs'), 'security:login-log': ('登录日志', 'Login logs'),
 'monitor:server': ('服务监控', 'Server monitoring'), 'monitor:request': ('请求分析', 'Request analytics'),
 'monitor:alert-rule': ('监控告警规则', 'Monitoring alert rules'),
 'monitor:alert-incident': ('监控告警事件', 'Monitoring incidents'),
 'monitor:alert-delivery': ('告警投递记录', 'Alert deliveries'),
 'sms:template': ('短信模板', 'SMS templates'),
 'sms:log': ('短信明细', 'SMS delivery details'),
 'dev:gen': ('代码生成', 'Code generation'), 'tenant': ('租户', 'Tenants'),
 'tenant:backup': ('租户备份', 'Tenant backups'), 'tenant:contract': ('合同', 'Contracts'),
 'tenant:invoice': ('发票', 'Invoices'), 'tenant:order': ('订单', 'Orders'),
 'tenant:package': ('套餐', 'Packages'), 'tenant:payment': ('支付流水', 'Payments'),
 'tenant:refund': ('退款记录', 'Refunds'),
 'tenant:renew-record': ('续费记录', 'Renewals'),
}
for code,info in GENERATED.items():RESOURCE_LABELS[code]=(info['name'],info['nameEn'])
assert set(RESOURCE_LABELS) == set(RESOURCES), 'Every resource needs a business-facing label'
for code, names in RESOURCE_LABELS.items():
 RESOURCES[code]['name'], RESOURCES[code]['nameEn'] = names
for code in ('system:notice','sms:template','sms:log'):
 RESOURCES[code]['module']='notification-center'
ROUTES={}; EXCLUSIONS={}

# Column names shared with other tables (e.g. notice target_ids) carry a different meaning in the operation log.
FIELD_NAMES={('security:oper-log','targetIds'):('操作对象编号','Target IDs'),('security:oper-log','targetType'):('操作对象类型','Target type'),('security:oper-log','traceId'):('链路编号','Trace ID')}

def add_field(resource,key,output=False,writable=False):
 info=RESOURCES[resource]; cols=TABLEINFO[info['table']]['columns']; col=snake(key)
 if resource in GENERATED:col=GENERATED[resource]['columns'].get(key,col)
 column_path=[]
 if '.' in key:
  root,*column_path=key.split('.');col=snake(root)
  if col not in cols:column_path=[]
 if col not in cols and COLUMN_ALIAS.get(key) in cols:col=COLUMN_ALIAS[key]
 if col not in cols:col=''
 fixed=''
 structural = key in STRUCTURAL if resource not in GENERATED else key in ('id',GENERATED[resource].get('treePid'))
 if structural:fixed='structure'
 if key in AUTHORITY and resource not in GENERATED:fixed='authority'
 if any(part in SECRET for part in key.split('.')) or re.search(r'(?:Hash|Ciphertext|PrivateKey)$',key):fixed='credential'
 field=info['fields'].setdefault(key,{'code':key,'name':LABELS.get(snake(key.split('.')[-1])) or cols.get(col,{}).get('name','').split('；')[0].split('，')[0] or english(key),'nameEn':english(key),'column':col,'columnPath':column_path,'group':'audit' if key in AUDIT else 'fixed' if fixed else 'business','sensitive':any(part in SENSITIVE for part in key.split('.')),'defaultMode':FIELD_DEFAULTS.get((resource,key),'readonly'),'allowedModes':[] if fixed else ['hidden','readonly'],'fixedReason':fixed,'output':False,'writable':False})
 if (resource,key) in FIELD_NAMES:field['name'],field['nameEn']=FIELD_NAMES[(resource,key)]
 field['output'] |= output
 if writable and not fixed and not info['readOnly']:
  field['writable']=True;field['allowedModes']=['hidden','readonly','editable'];field['defaultMode']=FIELD_DEFAULTS.get((resource,key),'editable')
 # Contact and financial fields keep their explicit business defaults.
 if resource=='member:tenant-member' and key in {'phone','email','realName','birthday','balance','points','remark'}:field.update(defaultMode='editable',allowedModes=['hidden','readonly','editable'],writable=True)
 return resource+'.'+key

# 导出列不一定出现在列表或详情，独立登记才能配置可见性。
for code,info in GENERATED.items():
 for field in info.get('exportFields',[]):add_field(code,field,output=True)

for path, methods in SPEC['paths'].items():
 if '/admin/' not in path:continue
 path=path.removeprefix('/api/v1')
 for method,op in methods.items():
  key=method.upper()+' '+path
  if any(path.startswith(prefix) for prefix in EXCLUDED_PREFIXES):EXCLUSIONS[key]='dedicated authority, personal identity, infrastructure or dynamic resource';continue
  perm=op.get('x-permission','');codes=re.findall(r'[a-z][a-z0-9:-]*:[a-zA-Z][a-zA-Z0-9:-]*',perm)
  owner=next((value for prefix,value in sorted(OVERRIDES.items(),key=lambda x:-len(x[0])) if path==prefix or path.startswith(prefix+'/')),None)
  if not owner:
   choices={resource for resource in TABLES if any(code==resource or code.startswith(resource+':') for code in codes)}
   choices={resource for resource in choices if not any(other.startswith(resource+':') for other in choices)}
   if len(choices)>1:raise ValueError('Explicit field owner required for '+key+': '+', '.join(sorted(choices)))
   if choices:owner=next(iter(choices))
  if not owner:EXCLUSIONS[key]='dedicated infrastructure or aggregate endpoint';continue
  request={}; response={}
  # Header and cookie parameters authenticate the request. Never expose them as resource fields.
  for par in op.get('parameters',[]):
   if par.get('in') in ('query','path'):request[par['name']]=par.get('schema',{})
  body=op.get('requestBody',{}).get('content',{}).get('application/json',{}).get('schema')
  if body:request.update(resolve(body).get('properties',{}))
  content=op.get('responses',{}).get('200',{}).get('content',{})
  schema=content.get('application/json',{}).get('schema',{})
  schema=resolve(schema).get('properties',{}).get('data',schema)
  outputs={}
  for prop,spec in walk(schema):
   # This operation returns a points balance, not the member's money balance.
   # Its immutable log ID is receipt identity and must survive redaction.
   if key == 'POST /admin/member/points/adjust' and prop == 'logId':continue
   # 路径和上级名称包含标题原文，跟随标题列的查看权限。hasChildren 和父级 ID 是树结构元数据。
   if GENERATED.get(owner,{}).get('treeTitle') and prop in ('items[].treePath','items[].treeParentName'):
    outputs[prop]=add_field(owner,GENERATED[owner]['treeTitle'],output=True)
    continue
   # 签名链接本身就能访问文件，始终用原附件列的权限过滤。
   if owner in GENERATED and prop in GENERATED[owner]['attachmentUrls']:
    outputs[prop]=add_field(owner,GENERATED[owner]['attachmentUrls'][prop],output=True)
    continue
   if owner in GENERATED:
    # 区分顶层的分页信息、列表记录以及详情。业务列名可与通用参数同名。
    if path.endswith('/list'):
     if not prop.startswith('items[].'):continue
     field=prop.removeprefix('items[].')
     if GENERATED[owner].get('treePid') and field=='hasChildren':continue
    elif path.endswith('/detail'):field=prop
    else:continue
    if field!='id':outputs[prop]=add_field(owner,field,output=True)
    continue
   if prop=='items[].os' and path in ('/admin/member/login-log/alerts','/admin/login-log/alerts','/admin/login-log/list'):
    outputs[prop]=add_field(owner,'userAgent' if owner=='member:login-log' else 'os',output=True)
    continue
   if prop.split('.')[-1].removesuffix('[]') in STRUCTURAL:continue
   parts=[part.removesuffix('[]') for part in prop.split('.') if part.removesuffix('[]') not in STRUCTURAL]
   # A root array is transport structure, not an empty business-field segment.
   field='.'.join(part for part in parts if part)
   if path in ('/admin/login-log/alerts','/admin/member/login-log/alerts'):
    # The alert list projects the same accounts, devices and timestamps as the source log.
    field={'accountId':'memberId' if owner=='member:login-log' else 'userId','deviceCount':'alertReason','locationCount':'alertReason','bothCount':'alertReason'}.get(field,field)
    if owner=='member:login-log':field={'browser':'userAgent','loginTime':'createdAt'}.get(field,field)
   if key == 'POST /admin/member/points/adjust' and prop == 'balance':field='points'
   # A tenant activity's action is read from the change detail of the operation log.
   if key == 'GET /admin/oper-log/tenant-activities' and field == 'action':field='changeDetail'
   if not field or field in STRUCTURAL or field in CONTROL:continue
   outputs[prop]=add_field(owner,field,output=True)
  inputs={};queries={}
  for prop,spec in request.items():
   if GENERATED.get(owner,{}).get('treePid') and method=='get':
    if prop in ('nodeId','excludeId'):continue
    if prop=='treeParentId':
     queries[prop]=add_field(owner,GENERATED[owner]['treePid'])
     continue
   if owner in GENERATED:
    if method=='get' and path.endswith('/list'):
     if prop in ('page','pageSize','sortBy','sortDirection','filters') or (prop=='pid' and GENERATED[owner].get('treePid')):continue
     field=GENERATED[owner]['queryFields'].get(prop,prop)
     queries[prop]=add_field(owner,field)
    elif method=='post' and (path.endswith(('/create','/update')) and prop!='id' or path.endswith('/status') and prop=='status'):
     inputs[prop]=add_field(owner,prop,writable=True)
    continue
   if prop in STRUCTURAL or prop in CONTROL:continue
   if key=='POST /admin/job-center/jobs/match-agents':
    field='handlerParams' if prop in {'paramNames','script'} else prop
    queries[prop]=add_field(owner,field)
    continue
   if method=='get' or path.endswith(('/list','/search','/options')):
    field={'createdFrom':'createdAt','createdTo':'createdAt','beginTime':'createdAt','endTime':'createdAt','lockedState':'lockedUntil','roleId':'roleIds','deptScopeId':'deptScopeIds'}.get(prop,prop)
    if owner=='security:login-log' and prop in ('beginTime','endTime'):field='loginTime'
    # Range bounds <column>From/<column>To (generated list queries) restrict the column itself.
    columns=TABLEINFO[RESOURCES[owner]['table']]['columns']
    bound=re.fullmatch(r'(.+?)(From|To)',field)
    if field==prop and bound and snake(prop) not in columns and snake(bound[1]) in columns:field=bound[1]
    # The operation-log module filter narrows the title column (module - action); the target filter matches target ids.
    if key=='GET /admin/job-center/executions' and prop in {'startedFrom','startedTo'}:field='startedAt'
    if key=='GET /admin/oper-log/list' and prop=='module':field='title'
    if key=='GET /admin/oper-log/list' and prop=='target':field='targetIds'
    queries[prop]=add_field(owner,field)
   else:
    children=walk(spec,prop) if resolve(spec).get('properties') else [(prop,spec)]
    for input_path,child in children:
     inputs[input_path]=add_field(owner,input_path,writable=True)
  RESOURCES[owner]['permissions']=sorted(set(RESOURCES[owner]['permissions']+codes))
  ROUTES[key]={'resource':owner,'inputs':inputs,'queries':queries,'outputs':outputs,'recordKey':'id' if 'id' in request else 'ids' if 'ids' in request and (owner not in GENERATED or path.endswith(('/status','/delete'))) else '', 'operation':op.get('operationId','')}
# Search aliases and resource ownership are reviewed against SchemaFor and service calls.
FILTER_OWNERS = {
 'exportTask':'system:export-task','operLog':'security:oper-log','loginLog':'security:login-log','docCategory':'cms:doc-category',
 'user':'system:user','role':'system:role','menu':'system:menu','dept':'system:dept','post':'system:post','notice':'system:notice','dictType':'system:dict-type','dictData':'system:dict-data','attachment':'system:attachment','cron':'system:cron','cronLog':'system:cron-log',
 'member':'member:tenant-member','memberGroup':'member:group','memberMenu':'member:menu','memberLevel':'member:level','memberNotice':'member:notice','memberCheckin':'member:checkin','memberPointsLog':'member:points-log','memberBalanceLog':'member:balance-log','memberLoginLog':'member:login-log',
 'cmsArticle':'cms:article','configApp':'config-center:app','configEnvironment':'config-center:environment','configCluster':'config-center:cluster','configNamespace':'config-center:namespace','configLink':'config-center:link','configItem':'config-center:item','configRelease':'config-center:release','configInstance':'config-center:instance',
 'taskEnvironment':'agent-manager:environment','taskConfiguration':'agent-manager:configuration','taskNode':'agent-manager:node','taskCA':'agent-manager:ca','taskEnrollment':'agent-manager:enrollment','taskCertificate':'agent-manager:certificate','taskDiagnostic':'agent-manager:diagnostic','job':'job-center:job','jobExecution':'job-center:execution','jobAlert':'job-center:alert','jobAlertEvent':'job-center:alert-event',
 'monitorAlert':'monitor:alert-rule','monitorIncident':'monitor:alert-incident','smsTemplate':'sms:template','smsLog':'sms:log','tenant':'tenant','tenantPackage':'tenant:package','tenantBackup':'tenant:backup','tenantOrder':'tenant:order','tenantPayment':'tenant:payment','tenantRefund':'tenant:refund','tenantInvoice':'tenant:invoice','tenantContract':'tenant:contract','gen':'dev:gen',
}
filter_catalog=json.loads((SERVER/'internal/library/listfilter/catalog.json').read_text())
for code in GENERATED:
 if code in filter_catalog:FILTER_OWNERS[code]=code
# Dedicated endpoints have no field policy or advanced filters. Their sort allowlist still applies.
SORT_ONLY = {'configChange','subscription','dataExport','templates','delivery','flowDefinition'}
for alias,config in filter_catalog.items():
 if alias in SORT_ONLY and config.get('sortable') and not config['fields']:continue
 if alias not in FILTER_OWNERS: raise ValueError('unclassified list filter '+alias)
 owner=FILTER_OWNERS[alias]
 for field in config['fields']:
  key=field['key']
  add_field(owner,key)
  deps=field.get('permissions',[])
  if deps:RESOURCES[owner]['fields'][key]['sources']=[owner+'.'+dep for dep in deps if dep!=key]
# Dragging writes a whole sibling group rather than a numeric field on an edit form.
for resource in ('system:dept','system:menu','member:menu'):
 add_field(resource,'sort',writable=True)
# Relations / aliases inherit every source restriction as well as their own mode.
SOURCES={
 'deptName':['system:dept.name'], 'categoryName':['cms:doc-category.name'],
 'leaderUserName':['system:user.realName','system:user.username'],
 'createdByName':['system:user.realName','system:user.username'],
 # 收款确认人是登记时的用户名快照，隐藏用户名的角色同样看不到它。
 'confirmedByName':['system:user.username'],
 'updatedByName':['system:user.realName','system:user.username'],
 'deletedByName':['system:user.realName','system:user.username'],
 # 邮箱是否已验证跟随邮箱：看不到邮箱的角色也看不到它的验证状态。
 'emailVerified':['member:tenant-member.email'],
}
for owner,info in RESOURCES.items():
 for key,field in info['fields'].items():
  deps=list(field.get('sources',[]))
  if key in SOURCES:deps+=SOURCES[key]
  if key=='accountCount' and owner in ('security:login-log','member:login-log'):
   deps += [owner+'.username',owner+('.userId' if owner=='security:login-log' else '.memberId')]
  if key in {'avatarUrl','avatarAttachmentId'} and 'avatar' in info['fields']:deps.append(owner+'.avatar')
  if key.endswith('Name') and key[:-4]+'Id' in info['fields']:deps.append(owner+'.'+key[:-4]+'Id')
  if key.endswith('Url') and key[:-3]+'Id' in info['fields']:deps.append(owner+'.'+key[:-3]+'Id')
  if deps:field['sources']=sorted(set(deps))
# Preserve the twelve original field permissions independent of route ownership.
for res,fields in {'system:user':['email','phone','realName','validFrom','validUntil'],'member:tenant-member':['phone','email','realName','birthday','balance','points','remark']}.items():
 for field in fields:add_field(res,field,output=True,writable=True)
# 配额覆盖值存在 tenant 表的 3 列上，作为租户的一个字段授权：能改它才能改配额，看不到它时租户详情里隐藏覆盖值。
add_field('tenant','quotaOverrides',output=True,writable=True)
for resource, info in RESOURCES.items():
 for column in ['deleted_at','deleted_by']:
  if column in TABLEINFO[info['table']]['columns']:add_field(resource,camel(column),output=True)
 for column,meta in TABLEINFO[info['table']]['columns'].items():
  key=camel(column)
  if any(f['column']==column for f in info['fields'].values()):continue
  add_field(resource,key)
  info['fields'][key].update(fixedReason='internal',allowedModes=[],group='fixed',defaultMode='hidden')
 info['fields']=sorted(info['fields'].values(),key=lambda x:(x['group']=='fixed',x['group']=='audit',x['code']))
# Derived/snapshot representations inherit their source business restrictions.
for owner,info in RESOURCES.items():
 for field in info['fields']:
  key=field['code'];leaf=key.split('.')[-1]
  sources=field.get('sources',[])
  if '.' in key:
   root=key.split('.')[0]
   source_owner=owner
   if owner.startswith('config-center:'):
    source_owner={'app':'config-center:app','environment':'config-center:environment','cluster':'config-center:cluster','namespace':'config-center:namespace','release':'config-center:release','latestRelease':'config-center:release'}.get(root,owner)
   if owner.startswith('job-center:'):
    source_owner={'job':'job-center:job','execution':'job-center:execution','shards':'job-center:shard','attempts':'job-center:attempt'}.get(root,owner)
   if source_owner+'.'+leaf!=owner+'.'+key and any(f['code']==leaf for f in RESOURCES[source_owner]['fields']):sources.append(source_owner+'.'+leaf)
  if key in {'hasValue','changeType'} and owner=='config-center:item':sources+=['config-center:item.value']
  if key in {'snapshot','diff','configurations','configuration','itemsSnapshot','beforeData','afterData','contentSnapshot'}:
   source_owner='config-center:item' if owner.startswith('config-center:') else 'job-center:job' if owner.startswith('job-center:') else owner
   sources += [source_owner+'.'+f['code'] for f in RESOURCES[source_owner]['fields'] if f['output'] and not f['fixedReason'] and f['code']!=key and f['code'] not in {'snapshot','diff','beforeData','afterData'}]
  if owner=='job-center:job':
   if key=='lastExecutionStatus':sources+=['job-center:execution.status','job-center:execution.createdAt']
   if key=='scheduleIssue':sources+=['job-center:job.status','job-center:job.triggerType']
   if key=='scheduleIssueAt':sources+=['job-center:job.scheduleIssue','job-center:job.nextTriggerAt']
   if key=='lastSuccessAt':sources+=['job-center:execution.status','job-center:execution.finishedAt']
   if key=='matched':sources+=['agent-manager:node.status','job-center:job.agentSelector','job-center:job.handlerType']
   if key=='times':sources+=['job-center:job.cronExpression','job-center:job.timezone']
  if owner=='job-center:execution':
   if key=='queuedMs':sources+=['job-center:execution.createdAt','job-center:execution.startedAt','job-center:execution.finishedAt']
   if key=='canRetry':sources+=['job-center:execution.status','job-center:job.handlerType']
  if owner.startswith('job-center:') and key in {'handlerParams','params','payload'} and owner!='job-center:job':sources.append('job-center:job.handlerParams')
  if owner=='config-center:item' and key in {'appName','environment','cluster','namespace'}:
   source_owner,source_field={'appName':('config-center:app','name'),'environment':('config-center:environment','code'),'cluster':('config-center:cluster','code'),'namespace':('config-center:namespace','name')}[key]
   sources.append(source_owner+'.'+source_field)
  if owner=='config-center:release' and key.startswith('diff.'):
   source_field={'oldValue':'value','newValue':'value','change':'value','key':'key','isSecret':'isSecret','valueType':'valueType'}.get(leaf)
   if source_field:sources.append('config-center:item.'+source_field)
  if key in {'createdByName','updatedByName','deletedByName'}:sources += ['system:user.realName','system:user.username']
  if owner=='system:attachment' and key=='uploader':sources += ['system:user.realName','system:user.username']
  if key == 'deptName':sources.append('system:dept.name')
  # 收款渠道类型名由渠道编码按请求语言翻译而来，看不到渠道编码的角色也看不到它。
  if key == 'providerTypeName':sources.append(owner+'.provider')
  if key == 'payMethodTypeName':sources.append(owner+'.payMethod')
  if key in {'jobName','jobCode'}:sources.append('job-center:job.'+('name' if key=='jobName' else 'code'))
  if key in {'environmentName','environmentCode'}:
   source='config-center:environment' if owner.startswith('config-center:') else 'agent-manager:environment'
   sources.append(source+'.'+('name' if key.endswith('Name') else 'code'))
  if key in {'clusterName','clusterCode'} and owner.startswith('config-center:'):sources.append('config-center:cluster.'+('name' if key.endswith('Name') else 'code'))
  if owner=='tenant' and key.startswith('quotas.') and leaf in {'overrideVal','effectiveValue'}:sources.append('tenant.quotaOverrides')
  # 服务监控的慢请求明细读的是操作日志，操作日志里隐藏的用户名和访问地址在这里也要隐藏。
  if owner=='monitor:server' and key in {'slowRequests.username','slowRequests.url'}:sources.append('security:oper-log.'+leaf)
  if sources:field['sources']=sorted(set(sources))
# Source columns for API projections of managed JSON settings.
for info in RESOURCES.values():
 for field in info['fields']:
  if (info['code'],field['code']) in {('sms:template','variables'),('dev:gen','columns'),('tenant','quotas')}:
   field.update(fixedReason='structure',group='fixed',allowedModes=[])
  if info['code']=='agent-manager:configuration' and field['code'] in {'certificateAuthorityId','certificateValidityDays'}:
   field['column']='settings';field['columnPath']=['__vogo'+field['code'][0].upper()+field['code'][1:]]
  if not field['column'] and field['code'] in {'itemIds','targetClusterIds','memberId','memberIds','groupId','templateId','orderId','key','disposition','all'}:
   field.update(fixedReason='structure',group='fixed',allowedModes=[])
  for alias,source in {('member:tenant-member','amount'):'member:tenant-member.balance',('job-center:job','params'):'job-center:job.handlerParams',('agent-manager:node','draining'):'agent-manager:node.status'}.items():
   if (info['code'],field['code'])==alias:field.setdefault('sources',[]).append(source)
# Boolean edit controls and status output share one physical state boundary.
for info in RESOURCES.values():
 fields={field['code']:field for field in info['fields']}
 if 'enabled' in fields and 'status' in fields and fields['enabled']['writable'] and not info['readOnly']:
  fields['status'].update(writable=True,allowedModes=['hidden','readonly','editable'],defaultMode='editable')
  fields['enabled'].setdefault('sources',[]).append(info['code']+'.status')
# Every representation of the same physical value shares restrictions. This
# includes CMS article/document views and boolean/status form aliases.
physical={}
for info in RESOURCES.values():
 for field in info['fields']:
  if field['column'] and not field['fixedReason']:
   physical.setdefault((info['table'],field['column'],tuple(field.get('columnPath',[]))),[]).append((info,field))
for aliases in physical.values():
 for info,field in aliases:
  field['sources']=sorted(set(field.get('sources',[])+[other['code']+'.'+value['code'] for other,value in aliases if other['code']+'.'+value['code']!=info['code']+'.'+field['code']]))
# Aggregate projections expose their source columns only when those columns are
# visible. Totals without a hidden grouping value retain normal row-scope rules.
AGGREGATES={
 'GET /admin/job-center/overview':('job-center:job',{'enabledJobCount':'job-center:job.status','runningExecutionCount':'job-center:execution.status','todayExecutionCount':'job-center:execution.createdAt','todaySuccessCount':'job-center:execution.status','todayFailedCount':'job-center:execution.status',
   'todayTimedOutCount':'job-center:execution.status','queuedExecutionCount':'job-center:execution.status',
   'failureRanking':'job-center:execution.status','failureRanking[].jobName':'job-center:execution.jobName',
   'failureRanking[].jobId':'job-center:execution.jobId','trend':'job-center:execution.createdAt',
   'trend[].abnormal':'job-center:execution.status','onlineAgentCount':'agent-manager:node.status'}),
 'GET /admin/dashboard/stats':('system:user',{'registerTrend':'system:user.createdAt','activeTrend':'security:login-log.loginTime','overview.todayLoginCount':'security:login-log.loginTime'}),
 'GET /admin/monitor/overview':('monitor:request',{'summary.errorRate':'monitor:request.errorCount','summary.p95Ms':'monitor:request.p95Ms','summary.slowCount':'monitor:request.slowCount','summary.activeMemberCount':'member:login-log.createdAt','summary.firingAlertCount':'monitor:alert-incident.status'}),
}
for route,(owner,outputs) in AGGREGATES.items():
 EXCLUSIONS.pop(route,None)
 # Resolve only reviewed source fields present in the registered contract.
 outputs={path:ref for path,ref in outputs.items() if any(r['code']+'.'+f['code']==ref for r in RESOURCES.values() for f in r['fields'])}
 ROUTES[route]={'resource':owner,'inputs':{},'queries':{},'outputs':outputs,'recordKey':'','operation':'aggregate'}
# The overview's hosts[] are the same host sample rows as the host trend's items[]
# (each node's latest sample), so they follow the host trend's field restrictions.
host_trend_outputs = ROUTES['GET /admin/monitor/hosts/trend']['outputs']
ROUTES['GET /admin/monitor/overview']['outputs'].update({'hosts[].' + path.removeprefix('items[].'): ref for path, ref in host_trend_outputs.items() if path.startswith('items[].')})
# Authority catalogs remain available to authorized role managers, while the
# role's ordinary business fields use the same rules as the list/editor.
# Each role write saves the profile and its four permission kinds atomically.
role_outputs = ROUTES['GET /admin/role/list']['outputs']
ROUTES['GET /admin/role/workspace'] = {'resource': 'system:role', 'inputs': {}, 'queries': {}, 'outputs': {'role.' + path.removeprefix('items[].'): ref for path, ref in role_outputs.items() if path.startswith('items[].')}, 'recordKey': 'id', 'operation': 'role-workspace'}
for route in ['POST /admin/role/permissions/create', 'POST /admin/role/permissions/update', 'GET /admin/role/workspace']:
 EXCLUSIONS.pop(route, None)
# Shard attempts return the same attempt rows as the execution detail's attempts[]:
# they must use the detail's attempts.* fields, not the execution's own same-named fields.
route='GET /admin/job-center/executions/shard-attempts'
detail_attempts={path.removeprefix('attempts[].'):ref for path,ref in ROUTES['GET /admin/job-center/executions/detail']['outputs'].items() if path.startswith('attempts[].')}
ROUTES[route]={**ROUTES[route],'outputs':{path:detail_attempts[path.removeprefix('items[].')] for path in ROUTES[route]['outputs']}}
# Template selection is authorized by notification:send, but still obeys the
# template's field visibility including variables derived from its content.
route = 'GET /admin/notification-center/sms-templates'
EXCLUSIONS.pop(route, None)
ROUTES[route] = {'resource': 'sms:template', 'inputs': {}, 'queries': {}, 'outputs': {'items[].name': 'sms:template.name', 'items[].content': 'sms:template.content', 'items[].variables': 'sms:template.content'}, 'recordKey': '', 'operation': 'list'}
# An immutable coverage inventory also accounts for internal and relationship columns.
inventory=[{'table':name,'owner':next((code for code,table in TABLES.items() if table==name),ASSOCIATIONS.get(name,'')),'classification':'internal' if name in INTERNAL else 'association' if name in ASSOCIATIONS else 'resource','columns':list(info['columns'])} for name,info in sorted(TABLEINFO.items())]
result={'version':1,'resources':list(RESOURCES.values()),'routes':ROUTES,'exclusions':EXCLUSIONS,'inventory':inventory,'filterOwners':FILTER_OWNERS}
encoded=json.dumps(result,ensure_ascii=False,sort_keys=True,indent=2)+'\n'
parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--check',action='store_true',help='fail if the committed field contract is stale')
args=parser.parse_args()
target=SERVER/'internal/library/fieldpolicy/catalog.json'
if args.check:
 # Formatters may change whitespace; compare the complete contract structure.
 if not target.exists() or json.loads(target.read_text())!=result:raise SystemExit('Field contract is stale: run python3 apps/server/hack/tools/field-catalog/field_catalog.py')
else:target.write_text(encoded)
print(f'{len(RESOURCES)} resources; {sum(len(r["fields"]) for r in RESOURCES.values())} fields; {len(ROUTES)} routes; {len(EXCLUSIONS)} dedicated routes; {len(inventory)} tables')
