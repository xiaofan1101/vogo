package service

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
)

type deletedDataResource struct {
	table          string
	fields         []string // Explicit, nonsensitive business identification fields.
	query          func(context.Context) *gdb.Model
	batch          bool
	userColumn     string
	deptColumn     string
	clearAudit     func(context.Context) any
	mutationFields []string
	filter         func(*gdb.Model) *gdb.Model
	seedCode       string // Existing page permission that determines package availability.
	platform       bool
	noTenant       bool
	noAudit        bool
	allScope       bool
	restoreReason  string
	purgeReason    string
	stringID       bool
}

// Registration is deliberately explicit: an existing deleted_at column alone
// does not authorize generic recovery of payments, credentials or executions.
var deletedDataResources = map[string]deletedDataResource{
	"system:user": {
		table: "admin_user", fields: []string{"username", "real_name"}, query: dao.AdminUser.Ctx,
		batch: true, userColumn: "id", deptColumn: "dept_id",
		clearAudit: func(ctx context.Context) any {
			return do.AdminUser{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:role": {
		table: "admin_role", fields: []string{"name", "code"}, query: dao.AdminRole.Ctx, batch: true,
		clearAudit: func(ctx context.Context) any {
			return do.AdminRole{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:menu": {
		table: "admin_menu", fields: []string{"title", "name", "path", "auth_code"}, query: dao.AdminMenu.Ctx, batch: true,
		clearAudit: func(ctx context.Context) any {
			return do.AdminMenu{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:dept": {
		table: "admin_dept", fields: []string{"name"}, query: dao.AdminDept.Ctx, batch: true, deptColumn: "id",
		clearAudit: func(ctx context.Context) any {
			return do.AdminDept{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:post": {
		table: "admin_post", fields: []string{"name", "code"}, query: dao.AdminPost.Ctx,
		clearAudit: func(ctx context.Context) any {
			return do.AdminPost{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
		},
	},
	"member:group": {
		table: "tenant_member_group", fields: []string{"name", "code"}, query: dao.TenantMemberGroup.Ctx,
		clearAudit: func(ctx context.Context) any {
			return do.TenantMemberGroup{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
		},
	},
	"member:menu": {
		table: "tenant_member_menu", fields: []string{"name", "path"}, query: dao.TenantMemberMenu.Ctx, batch: true,
		clearAudit: func(ctx context.Context) any {
			return do.TenantMemberMenu{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
		},
	},
	"system:dict-type": {table: "sys_dict_type", fields: []string{"name", "type"}, query: dao.SysDictType.Ctx, clearAudit: func(ctx context.Context) any {
		return do.SysDictType{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:dict-data": {table: "sys_dict_data", fields: []string{"dict_type", "label"}, query: dao.SysDictData.Ctx, clearAudit: func(ctx context.Context) any {
		return do.SysDictData{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteParentId: gdb.Raw("NULL")}
	}},
	"system:config": {table: "sys_config", fields: []string{"group_name", "name", "key"}, query: dao.SysConfig.Ctx, mutationFields: []string{"key", "value"}, clearAudit: func(ctx context.Context) any {
		return do.SysConfig{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:app-config": {table: "app_config", fields: []string{"config_key"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Shared(ctx, dao.AppConfig) }, platform: true, noTenant: true, filter: deletedAppConfigFilter, clearAudit: func(ctx context.Context) any {
		return do.AppConfig{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:notice": {table: "admin_notice", fields: []string{"title"}, query: dao.AdminNotice.Ctx, batch: true, clearAudit: func(ctx context.Context) any {
		return do.AdminNotice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"member:notice": {table: "tenant_member_notice", fields: []string{"title"}, query: dao.TenantMemberNotice.Ctx, batch: true, clearAudit: func(ctx context.Context) any {
		return do.TenantMemberNotice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"member:level": {table: "tenant_member_level", fields: []string{"name", "code"}, query: dao.TenantMemberLevel.Ctx, clearAudit: func(ctx context.Context) any {
		return do.TenantMemberLevel{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"member:tenant-member": {table: "tenant_member", fields: []string{"username"}, query: dao.TenantMember.Ctx, purgeReason: "identity", clearAudit: func(ctx context.Context) any {
		return do.TenantMember{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:category": {table: "cms_category", fields: []string{"name", "slug"}, query: dao.CmsCategory.Ctx, filter: deletedNonDocumentFilter, clearAudit: func(ctx context.Context) any {
		return do.CmsCategory{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:article": {table: "cms_article", fields: []string{"title", "slug"}, query: dao.CmsArticle.Ctx, filter: deletedNonDocumentFilter, mutationFields: []string{"type"}, clearAudit: func(ctx context.Context) any {
		return do.CmsArticle{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:doc-category": {table: "cms_category", fields: []string{"name", "slug"}, query: dao.CmsCategory.Ctx, filter: deletedDocumentFilter, mutationFields: []string{"type"}, seedCode: "cms:doc:list", clearAudit: func(ctx context.Context) any {
		return do.CmsCategory{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:doc": {table: "cms_article", fields: []string{"title", "slug"}, query: dao.CmsArticle.Ctx, filter: deletedDocumentFilter, mutationFields: []string{"type"}, clearAudit: func(ctx context.Context) any {
		return do.CmsArticle{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:page": {table: "cms_page", fields: []string{"title", "slug"}, query: dao.CmsPage.Ctx, clearAudit: func(ctx context.Context) any {
		return do.CmsPage{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"cms:block": {table: "cms_block", fields: []string{"page_slug", "code", "title"}, query: dao.CmsBlock.Ctx, mutationFields: []string{"page_slug"}, clearAudit: func(ctx context.Context) any {
		return do.CmsBlock{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteParentId: gdb.Raw("NULL")}
	}},
	"sms:template": {table: "sms_template", fields: []string{"code", "name"}, query: dao.SmsTemplate.Ctx, mutationFields: []string{"content"}, clearAudit: func(ctx context.Context) any {
		return do.SmsTemplate{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"sms:variable": {table: "sms_variable", fields: []string{"code", "name"}, query: dao.SmsVariable.Ctx, clearAudit: func(ctx context.Context) any {
		return do.SmsVariable{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:cron": {table: "sys_cron", fields: []string{"name", "group_name", "invoke_target"}, query: dao.SysCron.Ctx, clearAudit: func(ctx context.Context) any {
		return do.SysCron{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"monitor:alert-rule": {table: "monitor_alert_rule", fields: []string{"name", "metric"}, query: dao.MonitorAlertRule.Ctx, clearAudit: func(ctx context.Context) any {
		return do.MonitorAlertRule{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2, CurrentHits: 0}
	}},
	"monitor:alert-incident": {seedCode: "monitor:alert:list", table: "monitor_alert_incident", fields: []string{"metric", "summary"}, query: dao.MonitorAlertIncident.Ctx, noAudit: true, allScope: true, restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any { return do.MonitorAlertIncident{} }},
	"dev:gen": {platform: true, table: "gen_codes", fields: []string{"table_name", "module_name"}, query: dao.GenCodes.Ctx, clearAudit: func(ctx context.Context) any {
		return do.GenCodes{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"config-center:app": {table: "config_app", fields: []string{"app_id", "name"}, query: dao.ConfigApp.Ctx, clearAudit: func(ctx context.Context) any {
		return do.ConfigApp{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:environment": {table: "config_environment", fields: []string{"code", "name"}, query: dao.ConfigEnvironment.Ctx, seedCode: "config-center:app:list", clearAudit: func(ctx context.Context) any {
		return do.ConfigEnvironment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:cluster": {table: "config_cluster", fields: []string{"code", "name"}, query: dao.ConfigCluster.Ctx, seedCode: "config-center:app:list", clearAudit: func(ctx context.Context) any {
		return do.ConfigCluster{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:namespace": {table: "config_namespace", fields: []string{"name", "format"}, query: dao.ConfigNamespace.Ctx, seedCode: "config-center:item:list", clearAudit: func(ctx context.Context) any {
		return do.ConfigNamespace{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:link": {table: "config_namespace_link", fields: []string{"namespace_name"}, query: dao.ConfigNamespaceLink.Ctx, seedCode: "config-center:item:list", clearAudit: func(ctx context.Context) any {
		return do.ConfigNamespaceLink{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"config-center:item": {table: "config_item", fields: []string{"key", "value_type"}, query: dao.ConfigItem.Ctx, mutationFields: []string{"value", "is_secret", "status"}, clearAudit: func(ctx context.Context) any {
		return do.ConfigItem{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"config-center:access": {table: "config_access_key", fields: []string{"key_id", "name"}, query: dao.ConfigAccessKey.Ctx, restoreReason: "credential", purgeReason: "credential", clearAudit: func(ctx context.Context) any {
		return do.ConfigAccessKey{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:environment": {table: "agent_runtime_environment", fields: []string{"code", "name"}, query: dao.AgentRuntimeEnvironment.Ctx, batch: true, allScope: true, clearAudit: func(ctx context.Context) any {
		return do.AgentRuntimeEnvironment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"agent-manager:configuration": {table: "agent_configuration", fields: []string{"agent_type", "route_strategy"}, query: dao.AgentConfiguration.Ctx, allScope: true, clearAudit: func(ctx context.Context) any {
		return do.AgentConfiguration{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"agent-manager:node": {table: "agent_node", fields: []string{"agent_id", "name", "agent_type"}, query: dao.AgentNode.Ctx, allScope: true, restoreReason: "credential", purgeReason: "credential", clearAudit: func(ctx context.Context) any {
		return do.AgentNode{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:ca": {table: "agent_certificate_authority", fields: []string{"name", "fingerprint"}, query: dao.AgentCertificateAuthority.Ctx, allScope: true, seedCode: "agent-manager:configuration:list", restoreReason: "credential", purgeReason: "credential", clearAudit: func(ctx context.Context) any {
		return do.AgentCertificateAuthority{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:certificate": {table: "agent_node_certificate", fields: []string{"fingerprint", "serial_number"}, query: dao.AgentNodeCertificate.Ctx, allScope: true, seedCode: "agent-manager:configuration:list", restoreReason: "credential", purgeReason: "credential", clearAudit: func(ctx context.Context) any {
		return do.AgentNodeCertificate{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"agent-manager:enrollment": {table: "agent_enrollment_ticket", fields: []string{"status"}, query: dao.AgentEnrollmentTicket.Ctx, allScope: true, seedCode: "agent-manager:configuration:list", restoreReason: "credential", purgeReason: "credential", clearAudit: func(ctx context.Context) any {
		return do.AgentEnrollmentTicket{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:job": {table: "job_definition", fields: []string{"code", "name"}, query: dao.JobDefinition.Ctx, batch: true, userColumn: "created_by", deptColumn: "dept_id", clearAudit: func(ctx context.Context) any {
		return do.JobDefinition{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL"), Status: "disabled", ApiTriggerEnabled: false, ApiTokenId: "", ApiTokenHash: ""}
	}},
	"job-center:dependency": {table: "job_dependency", fields: []string{"condition"}, query: dao.JobDependency.Ctx, seedCode: "job-center:job:list", clearAudit: func(ctx context.Context) any {
		return do.JobDependency{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}
	}},
	"job-center:alert": {table: "job_alert_rule", fields: []string{"name", "channel"}, query: dao.JobAlertRule.Ctx, clearAudit: func(ctx context.Context) any {
		return do.JobAlertRule{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: "disabled"}
	}},
	"job-center:execution": {table: "job_execution", fields: []string{"job_code", "job_name"}, query: dao.JobExecution.Ctx, restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.JobExecution{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:shard": {table: "job_execution_shard", fields: []string{"status"}, query: dao.JobExecutionShard.Ctx, seedCode: "job-center:execution:list", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.JobExecutionShard{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:attempt": {table: "job_execution_attempt", fields: []string{"status"}, query: dao.JobExecutionAttempt.Ctx, seedCode: "job-center:execution:list", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.JobExecutionAttempt{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:log": {table: "job_log_chunk", fields: []string{"stream", "level"}, query: dao.JobLogChunk.Ctx, seedCode: "job-center:execution:list", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.JobLogChunk{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"job-center:alert-event": {table: "job_alert_event", fields: []string{"event_type", "channel", "status"}, query: dao.JobAlertEvent.Ctx, seedCode: "job-center:alert:list", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.JobAlertEvent{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:attachment": {table: "sys_attachment", fields: []string{"name", "ext", "driver"}, query: dao.SysAttachment.Ctx, mutationFields: []string{"path", "url", "size"}, clearAudit: func(ctx context.Context) any {
		return do.SysAttachment{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"system:export-task": {seedCode: "system:export:list", table: "sys_export_task", fields: []string{"export_type", "file_name", "status"}, query: dao.SysExportTask.Ctx, restoreReason: "export", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.SysExportTask{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant": {table: "tenant", fields: []string{"name", "schema_mode"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.Tenant) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:list", restoreReason: "archive", purgeReason: "archive", clearAudit: func(ctx context.Context) any {
		return do.Tenant{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:package": {table: "tenant_package", fields: []string{"name", "code"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantPackage) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:package:list", restoreReason: "", purgeReason: "", clearAudit: func(ctx context.Context) any {
		return do.TenantPackage{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL"), Status: 2}
	}},
	"tenant:quota": {table: "tenant_quota", fields: []string{"quota_key", "tenant_id"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantQuota) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:list", restoreReason: "", purgeReason: "", clearAudit: func(ctx context.Context) any {
		return do.TenantQuota{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:subscription": {table: "tenant_subscription", fields: []string{"tenant_id", "status"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantSubscription) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:commerce:list", restoreReason: "", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.TenantSubscription{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:order": {table: "tenant_order", fields: []string{"order_no", "subject", "tenant_id"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantOrder) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:commerce:list", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.TenantOrder{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:contract": {table: "tenant_contract", fields: []string{"name", "tenant_id"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantContract) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:commerce:contract", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.TenantContract{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
	"tenant:invoice": {table: "tenant_invoice", fields: []string{"title", "invoice_no", "tenant_id"}, query: func(ctx context.Context) *gdb.Model { return dbmodel.Public(ctx, dao.TenantInvoice) }, platform: true, noTenant: true, allScope: true, stringID: true, seedCode: "tenant:commerce:invoice", restoreReason: "history", purgeReason: "history", clearAudit: func(ctx context.Context) any {
		return do.TenantInvoice{UpdatedBy: bizctx.UserID(ctx), DeletedBy: gdb.Raw("NULL")}
	}},
}

// DeletedDataPermissionCodes is also consumed by route permission registration.
// The service always checks the selected resource again, using AND semantics
// for view + mutation permissions.
func DeletedDataPermissionCodes(action string) []string {
	codes := make([]string, 0, len(deletedDataResources))
	for key := range deletedDataResources {
		codes = append(codes, key+":deleted:"+action)
	}
	return codes
}

func isDeletedDataPermission(code string) bool {
	resource, action, ok := strings.Cut(code, ":deleted:")
	if !ok || (action != "list" && action != "restore" && action != "purge") {
		return false
	}
	_, ok = deletedDataResources[resource]
	return ok
}

type deletedOwnedRelation struct {
	table      string
	column     string
	query      func(context.Context) *gdb.Model
	clearAudit func() any
}

func deletedPermissionRelations(parent string) []deletedOwnedRelation {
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

func deletedDocumentFilter(m *gdb.Model) *gdb.Model { return m.Where("d.type", cmsDocumentType) }
func deletedNonDocumentFilter(m *gdb.Model) *gdb.Model {
	return m.Where("d.type <> ?", cmsDocumentType)
}
func deletedAppConfigFilter(m *gdb.Model) *gdb.Model {
	return m.Where("LEFT(LOWER(d.config_key), ?) <> ?", len("__vogo.internal."), "__vogo.internal.")
}

func deletedDataSeedCode(key string) string {
	if code := deletedDataResources[key].seedCode; code != "" {
		return code
	}
	return key + ":list"
}
