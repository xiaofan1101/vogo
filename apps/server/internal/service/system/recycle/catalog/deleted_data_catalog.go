package catalog

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	contentschema "vogo/internal/service/content/schema"
)

type DeletedDataResource struct {
	Table          string
	Fields         []string // Explicit, nonsensitive business identification fields.
	Query          func(context.Context) *gdb.Model
	Batch          bool
	UserColumn     string
	DeptColumn     string
	ClearAudit     func(context.Context) any
	MutationFields []string
	Filter         func(*gdb.Model) *gdb.Model
	seedCode       string // Existing page permission that determines package availability.
	Platform       bool
	NoTenant       bool
	NoAudit        bool
	AllScope       bool
	RestoreReason  string
	PurgeReason    string
	StringID       bool
}

// Registration is deliberately explicit: an existing deleted_at column alone
// does not authorize generic recovery of payments, credentials or executions.
var DeletedDataResources = map[string]DeletedDataResource{
	"system:user": {
		Table: "admin_user", Fields: []string{"username", "real_name"}, Query: dao.AdminUser.Ctx,
		Batch: true, UserColumn: "id", DeptColumn: "dept_id",
		ClearAudit: func(ctx context.Context) any {
			return do.AdminUser{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:role": {
		Table: "admin_role", Fields: []string{"name", "code"}, Query: dao.AdminRole.Ctx, Batch: true,
		ClearAudit: func(ctx context.Context) any {
			return do.AdminRole{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:menu": {
		Table: "admin_menu", Fields: []string{"title", "name", "path", "auth_code"}, Query: dao.AdminMenu.Ctx, Batch: true,
		ClearAudit: func(ctx context.Context) any {
			return do.AdminMenu{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:dept": {
		Table: "admin_dept", Fields: []string{"name"}, Query: dao.AdminDept.Ctx, Batch: true, DeptColumn: "id",
		ClearAudit: func(ctx context.Context) any {
			return do.AdminDept{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:post": {
		Table: "admin_post", Fields: []string{"name", "code"}, Query: dao.AdminPost.Ctx,
		ClearAudit: func(ctx context.Context) any {
			return do.AdminPost{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
		},
	},
	"member:group": {
		Table: "tenant_member_group", Fields: []string{"name", "code"}, Query: dao.TenantMemberGroup.Ctx,
		ClearAudit: func(ctx context.Context) any {
			return do.TenantMemberGroup{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
		},
	},
	"member:menu": {
		Table: "tenant_member_menu", Fields: []string{"name", "path"}, Query: dao.TenantMemberMenu.Ctx, Batch: true,
		ClearAudit: func(ctx context.Context) any {
			return do.TenantMemberMenu{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:dict-type": {Table: "sys_dict_type", Fields: []string{"name", "type"}, Query: dao.SysDictType.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.SysDictType{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:dict-data": {Table: "sys_dict_data", Fields: []string{"dict_type", "label"}, Query: dao.SysDictData.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.SysDictData{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteParentId: gdb.Raw("NULL")}
	}},
	"system:config": {Table: "sys_config", Fields: []string{"group_name", "name", "key"}, Query: dao.SysConfig.Ctx, MutationFields: []string{"key", "value"}, ClearAudit: func(ctx context.Context) any {
		return do.SysConfig{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:app-config": {Table: "app_config", Fields: []string{"config_key"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Shared(ctx, dao.AppConfig) }, Platform: true, NoTenant: true, Filter: deletedAppConfigFilter, ClearAudit: func(ctx context.Context) any {
		return do.AppConfig{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:notice": {Table: "admin_notice", Fields: []string{"title"}, Query: dao.AdminNotice.Ctx, Batch: true, ClearAudit: func(ctx context.Context) any {
		return do.AdminNotice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"member:notice": {Table: "tenant_member_notice", Fields: []string{"title"}, Query: dao.TenantMemberNotice.Ctx, Batch: true, ClearAudit: func(ctx context.Context) any {
		return do.TenantMemberNotice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"member:level": {Table: "tenant_member_level", Fields: []string{"name", "code"}, Query: dao.TenantMemberLevel.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.TenantMemberLevel{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"member:tenant-member": {Table: "tenant_member", Fields: []string{"username"}, Query: dao.TenantMember.Ctx, PurgeReason: "identity", ClearAudit: func(ctx context.Context) any {
		return do.TenantMember{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:category": {Table: "cms_category", Fields: []string{"name", "slug"}, Query: dao.CmsCategory.Ctx, Filter: deletedNonDocumentFilter, ClearAudit: func(ctx context.Context) any {
		return do.CmsCategory{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:article": {Table: "cms_article", Fields: []string{"title", "slug"}, Query: dao.CmsArticle.Ctx, Filter: deletedNonDocumentFilter, MutationFields: []string{"type"}, ClearAudit: func(ctx context.Context) any {
		return do.CmsArticle{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:doc-category": {Table: "cms_category", Fields: []string{"name", "slug"}, Query: dao.CmsCategory.Ctx, Filter: deletedDocumentFilter, MutationFields: []string{"type"}, seedCode: "cms:doc:list", ClearAudit: func(ctx context.Context) any {
		return do.CmsCategory{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:doc": {Table: "cms_article", Fields: []string{"title", "slug"}, Query: dao.CmsArticle.Ctx, Filter: deletedDocumentFilter, MutationFields: []string{"type"}, ClearAudit: func(ctx context.Context) any {
		return do.CmsArticle{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:page": {Table: "cms_page", Fields: []string{"title", "slug"}, Query: dao.CmsPage.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.CmsPage{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:block": {Table: "cms_block", Fields: []string{"page_slug", "code", "title"}, Query: dao.CmsBlock.Ctx, MutationFields: []string{"page_slug"}, ClearAudit: func(ctx context.Context) any {
		return do.CmsBlock{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteParentId: gdb.Raw("NULL")}
	}},
	"sms:template": {Table: "sms_template", Fields: []string{"code", "name"}, Query: dao.SmsTemplate.Ctx, MutationFields: []string{"content"}, ClearAudit: func(ctx context.Context) any {
		return do.SmsTemplate{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"sms:variable": {Table: "sms_variable", Fields: []string{"code", "name"}, Query: dao.SmsVariable.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.SmsVariable{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:cron": {Table: "sys_cron", Fields: []string{"name", "group_name", "invoke_target"}, Query: dao.SysCron.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.SysCron{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"monitor:alert-rule": {Table: "monitor_alert_rule", Fields: []string{"name", "metric"}, Query: dao.MonitorAlertRule.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.MonitorAlertRule{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2, CurrentHits: 0}
	}},
	"monitor:alert-incident": {seedCode: "monitor:alert:list", Table: "monitor_alert_incident", Fields: []string{"metric", "summary"}, Query: dao.MonitorAlertIncident.Ctx, NoAudit: true, AllScope: true, RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any { return do.MonitorAlertIncident{} }},
	"dev:gen": {Platform: true, Table: "gen_codes", Fields: []string{"table_name", "module_name"}, Query: dao.GenCodes.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.GenCodes{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"config-center:app": {Table: "config_app", Fields: []string{"app_id", "name"}, Query: dao.ConfigApp.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.ConfigApp{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:environment": {Table: "config_environment", Fields: []string{"code", "name"}, Query: dao.ConfigEnvironment.Ctx, seedCode: "config-center:app:list", ClearAudit: func(ctx context.Context) any {
		return do.ConfigEnvironment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:cluster": {Table: "config_cluster", Fields: []string{"code", "name"}, Query: dao.ConfigCluster.Ctx, seedCode: "config-center:app:list", ClearAudit: func(ctx context.Context) any {
		return do.ConfigCluster{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:namespace": {Table: "config_namespace", Fields: []string{"name", "format"}, Query: dao.ConfigNamespace.Ctx, seedCode: "config-center:item:list", ClearAudit: func(ctx context.Context) any {
		return do.ConfigNamespace{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:link": {Table: "config_namespace_link", Fields: []string{"namespace_name"}, Query: dao.ConfigNamespaceLink.Ctx, seedCode: "config-center:item:list", ClearAudit: func(ctx context.Context) any {
		return do.ConfigNamespaceLink{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:item": {Table: "config_item", Fields: []string{"key", "value_type"}, Query: dao.ConfigItem.Ctx, MutationFields: []string{"value", "is_secret", "status"}, ClearAudit: func(ctx context.Context) any {
		return do.ConfigItem{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:environment": {Table: "agent_runtime_environment", Fields: []string{"code", "name"}, Query: dao.AgentRuntimeEnvironment.Ctx, Batch: true, AllScope: true, ClearAudit: func(ctx context.Context) any {
		return do.AgentRuntimeEnvironment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"agent-manager:configuration": {Table: "agent_configuration", Fields: []string{"agent_type", "route_strategy"}, Query: dao.AgentConfiguration.Ctx, AllScope: true, ClearAudit: func(ctx context.Context) any {
		return do.AgentConfiguration{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"agent-manager:node": {Table: "agent_node", Fields: []string{"agent_id", "name", "agent_type"}, Query: dao.AgentNode.Ctx, AllScope: true, RestoreReason: "credential", PurgeReason: "credential", ClearAudit: func(ctx context.Context) any {
		return do.AgentNode{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:ca": {Table: "agent_certificate_authority", Fields: []string{"name", "fingerprint"}, Query: dao.AgentCertificateAuthority.Ctx, AllScope: true, seedCode: "agent-manager:configuration:list", RestoreReason: "credential", PurgeReason: "credential", ClearAudit: func(ctx context.Context) any {
		return do.AgentCertificateAuthority{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:certificate": {Table: "agent_node_certificate", Fields: []string{"fingerprint", "serial_number"}, Query: dao.AgentNodeCertificate.Ctx, AllScope: true, seedCode: "agent-manager:configuration:list", RestoreReason: "credential", PurgeReason: "credential", ClearAudit: func(ctx context.Context) any {
		return do.AgentNodeCertificate{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:enrollment": {Table: "agent_enrollment_ticket", Fields: []string{"status"}, Query: dao.AgentEnrollmentTicket.Ctx, AllScope: true, seedCode: "agent-manager:configuration:list", RestoreReason: "credential", PurgeReason: "credential", ClearAudit: func(ctx context.Context) any {
		return do.AgentEnrollmentTicket{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:job": {Table: "job_definition", Fields: []string{"code", "name"}, Query: dao.JobDefinition.Ctx, Batch: true, UserColumn: "created_by", DeptColumn: "dept_id", ClearAudit: func(ctx context.Context) any {
		return do.JobDefinition{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled", ApiTriggerEnabled: false}
	}},
	"job-center:dependency": {Table: "job_dependency", Fields: []string{"condition"}, Query: dao.JobDependency.Ctx, seedCode: "job-center:job:list", ClearAudit: func(ctx context.Context) any {
		return do.JobDependency{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"job-center:alert": {Table: "job_alert_rule", Fields: []string{"name", "channel"}, Query: dao.JobAlertRule.Ctx, ClearAudit: func(ctx context.Context) any {
		return do.JobAlertRule{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"job-center:execution": {Table: "job_execution", Fields: []string{"job_code", "job_name"}, Query: dao.JobExecution.Ctx, RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.JobExecution{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:shard": {Table: "job_execution_shard", Fields: []string{"status"}, Query: dao.JobExecutionShard.Ctx, seedCode: "job-center:execution:list", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.JobExecutionShard{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:attempt": {Table: "job_execution_attempt", Fields: []string{"status"}, Query: dao.JobExecutionAttempt.Ctx, seedCode: "job-center:execution:list", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.JobExecutionAttempt{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:log": {Table: "job_log_chunk", Fields: []string{"stream", "level"}, Query: dao.JobLogChunk.Ctx, seedCode: "job-center:execution:list", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.JobLogChunk{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:alert-event": {Table: "job_alert_event", Fields: []string{"event_type", "channel", "status"}, Query: dao.JobAlertEvent.Ctx, seedCode: "job-center:alert:list", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.JobAlertEvent{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:attachment": {Table: "sys_attachment", Fields: []string{"name", "ext", "driver"}, Query: dao.SysAttachment.Ctx, MutationFields: []string{"path", "url", "size"}, ClearAudit: func(ctx context.Context) any {
		return do.SysAttachment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:export-task": {seedCode: "system:export:list", Table: "sys_export_task", Fields: []string{"export_type", "file_name", "status"}, Query: dao.SysExportTask.Ctx, RestoreReason: "export", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.SysExportTask{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant": {Table: "tenant", Fields: []string{"name", "schema_mode"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.Tenant) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:list", RestoreReason: "archive", PurgeReason: "archive", ClearAudit: func(ctx context.Context) any {
		return do.Tenant{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:package": {Table: "tenant_package", Fields: []string{"name", "code"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantPackage) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:package:list", RestoreReason: "", PurgeReason: "", ClearAudit: func(ctx context.Context) any {
		return do.TenantPackage{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"tenant:quota": {Table: "tenant_quota", Fields: []string{"quota_key", "tenant_id"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantQuota) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:list", RestoreReason: "", PurgeReason: "", ClearAudit: func(ctx context.Context) any {
		return do.TenantQuota{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:subscription": {Table: "tenant_subscription", Fields: []string{"tenant_id", "status"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantSubscription) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:commerce:list", RestoreReason: "", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.TenantSubscription{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:order": {Table: "tenant_order", Fields: []string{"order_no", "subject", "tenant_id"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantOrder) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:commerce:list", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.TenantOrder{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:contract": {Table: "tenant_contract", Fields: []string{"name", "tenant_id"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantContract) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:commerce:contract", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.TenantContract{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:invoice": {Table: "tenant_invoice", Fields: []string{"title", "invoice_no", "tenant_id"}, Query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantInvoice) }, Platform: true, NoTenant: true, AllScope: true, StringID: true, seedCode: "tenant:commerce:invoice", RestoreReason: "history", PurgeReason: "history", ClearAudit: func(ctx context.Context) any {
		return do.TenantInvoice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
}

// DeletedDataPermissionCodes is also consumed by route permission registration.
// The service always checks the selected resource again, using AND semantics
// for view + mutation permissions.
func DeletedDataPermissionCodes(action string) []string {
	codes := make([]string, 0, len(DeletedDataResources))
	for key := range DeletedDataResources {
		codes = append(codes, key+":deleted:"+action)
	}
	return codes
}

func IsDeletedDataPermission(code string) bool {
	resource, action, ok := strings.Cut(code, ":deleted:")
	if !ok || (action != "list" && action != "restore" && action != "purge") {
		return false
	}
	_, ok = DeletedDataResources[resource]
	return ok
}

type deletedOwnedRelation struct {
	Table      string
	Column     string
	Query      func(context.Context) *gdb.Model
	ClearAudit func() any
}

func DeletedPermissionRelations(parent string) []deletedOwnedRelation {
	memberMenu := func(column string) deletedOwnedRelation {
		return deletedOwnedRelation{"tenant_member_group_menu", column, dao.TenantMemberGroupMenu.Ctx, func() any {
			return do.TenantMemberGroupMenu{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}
	}
	userRole := func(column string) deletedOwnedRelation {
		return deletedOwnedRelation{"admin_user_role", column, dao.AdminUserRole.Ctx, func() any {
			return do.AdminUserRole{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}
	}
	userDept := func(column string) deletedOwnedRelation {
		return deletedOwnedRelation{"admin_user_data_scope", column, dao.AdminUserDataScope.Ctx, func() any {
			return do.AdminUserDataScope{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}
	}
	roleMenu := func(column string) deletedOwnedRelation {
		return deletedOwnedRelation{"admin_role_menu", column, dao.AdminRoleMenu.Ctx, func() any {
			return do.AdminRoleMenu{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}
	}
	roleDept := func(column string) deletedOwnedRelation {
		return deletedOwnedRelation{"admin_role_dept", column, dao.AdminRoleDept.Ctx, func() any {
			return do.AdminRoleDept{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}
	}
	switch parent {
	case "admin_notice":
		return []deletedOwnedRelation{{"admin_notice_recipient", "notice_id", dao.AdminNoticeRecipient.Ctx, func() any { return do.AdminNoticeRecipient{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")} }}}
	case "tenant_member_notice":
		return []deletedOwnedRelation{{"tenant_member_notice_recipient", "notice_id", dao.TenantMemberNoticeRecipient.Ctx, func() any {
			return do.TenantMemberNoticeRecipient{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		}}}
	case "agent_runtime_environment":
		return []deletedOwnedRelation{{"agent_configuration", "runtime_environment_id", dao.AgentConfiguration.Ctx, func() any {
			return do.AgentConfiguration{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled", TrustedExecution: false}
		}}}
	case "job_definition":
		return []deletedOwnedRelation{
			{"job_dependency", "parent_job_id", dao.JobDependency.Ctx, func() any {
				return do.JobDependency{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
			}},
			{"job_dependency", "child_job_id", dao.JobDependency.Ctx, func() any {
				return do.JobDependency{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
			}},
		}
	case "admin_user":
		return []deletedOwnedRelation{userRole("user_id"), userDept("user_id")}
	case "admin_role":
		return []deletedOwnedRelation{roleMenu("role_id"), roleDept("role_id"), userRole("role_id")}
	case "admin_menu":
		return []deletedOwnedRelation{roleMenu("menu_id")}
	case "admin_dept":
		return []deletedOwnedRelation{roleDept("dept_id"), userDept("dept_id")}
	case "tenant_member_menu":
		return []deletedOwnedRelation{memberMenu("menu_id")}
	case "tenant_member_group":
		return []deletedOwnedRelation{memberMenu("group_id")}
	default:
		return nil
	}
}

func deletedDocumentFilter(m *gdb.Model) *gdb.Model {
	return m.Where("d.type", contentschema.DocumentType)
}
func deletedNonDocumentFilter(m *gdb.Model) *gdb.Model {
	return m.Where("d.type <> ?", contentschema.DocumentType)
}
func deletedAppConfigFilter(m *gdb.Model) *gdb.Model {
	return m.Where("LEFT(LOWER(d.config_key), ?) <> ?", len("__vogo.internal."), "__vogo.internal.")
}

func DeletedDataSeedCode(key string) string {
	if code := DeletedDataResources[key].seedCode; code != "" {
		return code
	}
	return key + ":list"
}
