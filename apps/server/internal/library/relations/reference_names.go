package relations

import (
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
)

// referenceTableNames 是删除被拦时提示里引用方的名称编码：子表 → 编码。提示只给名称和条数，不给表名、ID 或记录内容。
// TenantOrphanRelations 里的每张子表都要登记（TestReferencingTablesHaveDisplayNames）；代码生成的模块由生成的 service 在
// init 里用 RegisterGeneratedTableName 登记。
var referenceTableNames = map[string]string{
	"admin_dept":                     "relations.tables.admin_dept",
	"open_api_app":                   "relations.tables.open_api_app",
	"open_api_token":                 "relations.tables.open_api_token",
	"admin_employee":                 "relations.tables.admin_employee",
	"admin_employee_department":      "relations.tables.admin_employee_department",
	"admin_external_identity":        "relations.tables.admin_external_identity",
	"admin_identity_mapping":         "relations.tables.admin_identity_mapping",
	"admin_identity_org_unit":        "relations.tables.admin_identity_org_unit",
	"admin_identity_role_grant":      "relations.tables.admin_identity_role_grant",
	"admin_identity_source":          "relations.tables.admin_identity_source",
	"admin_identity_sync_item":       "relations.tables.admin_identity_sync_item",
	"admin_identity_sync_run":        "relations.tables.admin_identity_sync_run",
	"admin_identity_ticket":          "relations.tables.admin_identity_ticket",
	"admin_menu":                     "relations.tables.admin_menu",
	"admin_notice_recipient":         "relations.tables.admin_notice_recipient",
	"admin_role_dept":                "relations.tables.admin_role_dept",
	"admin_role_menu":                "relations.tables.admin_role_menu",
	"admin_user":                     "relations.tables.admin_user",
	"admin_user_data_scope":          "relations.tables.admin_user_data_scope",
	"admin_user_role":                "relations.tables.admin_user_role",
	"agent_certificate_authority":    "relations.tables.agent_certificate_authority",
	"agent_configuration":            "relations.tables.agent_configuration",
	"agent_diagnostic_sample":        "relations.tables.agent_diagnostic_sample",
	"diagnostic_capture_chunk":       "relations.tables.diagnostic_capture_chunk",
	"agent_enrollment_ticket":        "relations.tables.agent_enrollment_ticket",
	"agent_node":                     "relations.tables.agent_node",
	"agent_node_certificate":         "relations.tables.agent_node_certificate",
	"cms_article":                    "relations.tables.cms_article",
	"cms_category":                   "relations.tables.cms_category",
	"config_cluster":                 "relations.tables.config_cluster",
	"config_environment":             "relations.tables.config_environment",
	"config_instance":                "relations.tables.config_instance",
	"config_item":                    "relations.tables.config_item",
	"config_namespace":               "relations.tables.config_namespace",
	"config_namespace_link":          "relations.tables.config_namespace_link",
	"config_release":                 "relations.tables.config_release",
	"flow_definition_role":           "relations.tables.flow_definition_role",
	"flow_event":                     "relations.tables.flow_event",
	"flow_task":                      "relations.tables.flow_task",
	"flow_version":                   "relations.tables.flow_version",
	"job_alert_event":                "relations.tables.job_alert_event",
	"job_alert_rule":                 "relations.tables.job_alert_rule",
	"job_definition":                 "relations.tables.job_definition",
	"job_dependency":                 "relations.tables.job_dependency",
	"job_execution":                  "relations.tables.job_execution",
	"job_execution_attempt":          "relations.tables.job_execution_attempt",
	"job_execution_shard":            "relations.tables.job_execution_shard",
	"job_log_chunk":                  "relations.tables.job_log_chunk",
	"monitor_alert_delivery":         "relations.tables.monitor_alert_delivery",
	"monitor_alert_incident":         "relations.tables.monitor_alert_incident",
	"sms_send_log":                   "relations.tables.sms_send_log",
	"sys_attachment_chunk_part":      "relations.tables.sys_attachment_chunk_part",
	"sys_attachment_delete_queue":    "relations.tables.sys_attachment_delete_queue",
	"sys_dict_data":                  "relations.tables.sys_dict_data",
	"sys_export_task":                "relations.tables.sys_export_task",
	"sys_gallery_image":              "relations.tables.sys_gallery_image",
	"sys_login_log":                  "relations.tables.sys_login_log",
	"tenant_member":                  "relations.tables.tenant_member",
	"tenant_member_balance_log":      "relations.tables.tenant_member_balance_log",
	"tenant_member_checkin":          "relations.tables.tenant_member_checkin",
	"tenant_member_group_menu":       "relations.tables.tenant_member_group_menu",
	"tenant_member_login_log":        "relations.tables.tenant_member_login_log",
	"tenant_member_menu":             "relations.tables.tenant_member_menu",
	"tenant_member_notice_recipient": "relations.tables.tenant_member_notice_recipient",
	"tenant_member_points_log":       "relations.tables.tenant_member_points_log",
}

// unnamedReferenceTable 是没有登记名称的引用方：提示写「其他数据」，不把表名显示给操作人。
const unnamedReferenceTable = "relations.tables.other"

// RegisterGeneratedTableName 登记代码生成器生成的模块的表在删除被拦的提示里的名称编码（文案是生成配置里的表注释，由生成器
// 写进模块的翻译表），由生成的 service 在 init 里、登记租户表和引用列之后调用（之后只读，不加锁）。手写模块的表已有名称时不变。
func RegisterGeneratedTableName(table, key string) {
	if !tenancy.IsTenantScopedTable(table) {
		panic("generated reference table " + table + " is not a registered tenant table")
	}
	if key == "" {
		panic("empty reference table name for " + table)
	}
	if _, ok := referenceTableNames[table]; ok {
		return
	}
	referenceTableNames[table] = key
}

// referenceTableName 是引用方在提示里的名称。
func referenceTableName(table string) i18n.Message {
	if key, ok := referenceTableNames[table]; ok {
		return i18n.M(key)
	}
	return i18n.M(unnamedReferenceTable)
}
