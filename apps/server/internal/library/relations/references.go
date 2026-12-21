package relations

// Only ownership relations are orphan failures. Historical/revocable identities
// may be absent after retention or account removal and are never re-authorized.
var FlowSnapshotReferences = map[string]bool{
	"flow_definition.published_version_id": true,
	"flow_definition_role.role_id":         true,
	"flow_instance.definition_id":          true, "flow_instance.version_id": true, "flow_instance.initiator_id": true, "flow_instance.dept_id": true,
	"flow_task.assignee_id": true, "flow_task.original_user_id": true,
	"flow_event.task_id": true, "flow_event.actor_id": true,
	"flow_delegation.user_id": true, "flow_delegation.delegate_id": true,
}

// These are revocable authorization references, not ownership relations.
// Retaining a revoked binding is safe: every external call requires a live parent.
// 开发者资料指向会员也是可撤销引用：会员停用或删除后开发者的应用一律拒绝调用，资料保留，不拦会员的删除。
var managedAPIRevocableReferences = map[string]bool{
	"open_api_app.config_app_id":                  true,
	"open_api_app.config_environment_id":          true,
	"open_api_app.job_id":                         true,
	"open_api_developer.member_id":                true,
	"open_api_registration.config_app_id":         true,
	"open_api_registration.config_environment_id": true,
	"open_api_registration.job_id":                true,
}

// TenantReferenceColumns 登记租户表里「哪张表的哪一列指向哪张表」（项目禁止数据库外键）：子表 → 列 → 父表。
// 删除前的引用检查、孤儿巡检、回收站和引用选项、附件引用、代码生成都按它查；代码生成的模块由生成的代码在 init 里登记进来。
var TenantReferenceColumns = map[string]map[string]string{
	"admin_identity_source":     {"root_dept_id": "admin_dept"},
	"admin_external_identity":   {"source_id": "admin_identity_source", "user_id": "admin_user", "employee_id": "admin_employee"},
	"admin_employee":            {"user_id": "admin_user", "primary_identity_id": "admin_external_identity", "primary_dept_id": "admin_dept", "merged_into_id": "admin_employee"},
	"admin_employee_department": {"employee_id": "admin_employee", "identity_id": "admin_external_identity", "dept_id": "admin_dept"},
	"admin_identity_org_unit":   {"source_id": "admin_identity_source", "dept_id": "admin_dept"},
	"admin_identity_mapping":    {"source_id": "admin_identity_source", "role_id": "admin_role"},
	"admin_identity_role_grant": {"source_id": "admin_identity_source", "identity_id": "admin_external_identity", "mapping_id": "admin_identity_mapping", "user_id": "admin_user", "role_id": "admin_role"},
	"admin_identity_sync_run":   {"source_id": "admin_identity_source"},
	"admin_identity_sync_item":  {"run_id": "admin_identity_sync_run"},
	"admin_identity_ticket":     {"source_id": "admin_identity_source"},
	"flow_definition":           {"published_version_id": "flow_version"},
	"flow_version":              {"definition_id": "flow_definition"},
	"flow_definition_role":      {"definition_id": "flow_definition", "role_id": "admin_role"},
	"flow_instance":             {"definition_id": "flow_definition", "version_id": "flow_version", "initiator_id": "admin_user", "dept_id": "admin_dept"},
	"flow_task":                 {"instance_id": "flow_instance", "assignee_id": "admin_user", "original_user_id": "admin_user"},
	"flow_event":                {"instance_id": "flow_instance", "task_id": "flow_task", "actor_id": "admin_user"},
	"flow_delegation":           {"user_id": "admin_user", "delegate_id": "admin_user"},
	"open_api_registration":     {"config_app_id": "config_app", "config_environment_id": "config_environment", "job_id": "job_definition"},
	"notification_delivery":     {"notice_id": "admin_notice", "user_id": "admin_user"},
	"open_api_token":            {"app_id": "open_api_app"},
	"open_api_app":              {"developer_id": "open_api_developer", "config_app_id": "config_app", "config_environment_id": "config_environment", "job_id": "job_definition"},
	"open_api_developer":        {"member_id": "tenant_member"},
	"sys_dict_data":             {"delete_parent_id": "sys_dict_type"},
	"admin_user": {
		"identity_source_id":   "admin_identity_source",
		"dept_id":              "admin_dept",
		"avatar_attachment_id": "sys_attachment",
	},
	"admin_user_role": {
		"role_id": "admin_role",
		"user_id": "admin_user",
	},
	"admin_user_data_scope": {
		"user_id": "admin_user",
		"dept_id": "admin_dept",
	},
	"admin_notice_recipient": {
		"notice_id": "admin_notice",
		"user_id":   "admin_user",
	},
	"admin_menu": {
		"pid": "admin_menu",
	},
	"admin_role_menu": {
		"menu_id": "admin_menu",
		"role_id": "admin_role",
	},
	"admin_dept": {
		"identity_source_id": "admin_identity_source",
		"pid":                "admin_dept",
		"leader_user_id":     "admin_user",
	},
	"admin_role_dept": {
		"role_id": "admin_role",
		"dept_id": "admin_dept",
	},
	"cms_category": {
		"pid": "cms_category",
	},
	"cms_article": {
		"category_id": "cms_category",
	},
	"sys_attachment_delete_queue": {
		"attachment_id": "sys_attachment",
	},
	"sys_attachment_chunk_part": {
		"upload_id": "sys_attachment_chunk_upload",
	},
	"sys_export_task": {
		"attachment_id": "sys_attachment",
	},
	"sys_gallery_image": {
		"attachment_id": "sys_attachment",
	},
	"tenant_member": {
		"level_id":             "tenant_member_level",
		"group_id":             "tenant_member_group",
		"avatar_attachment_id": "sys_attachment",
	},
	"tenant_member_points_log": {
		"member_id": "tenant_member",
	},
	"tenant_member_login_log": {
		"member_id": "tenant_member",
	},
	"sys_login_log": {
		"user_id": "admin_user",
	},
	"tenant_member_menu": {
		"pid": "tenant_member_menu",
	},
	"tenant_member_group_menu": {
		"group_id": "tenant_member_group",
		"menu_id":  "tenant_member_menu",
	},
	"tenant_member_balance_log": {
		"member_id": "tenant_member",
	},
	"tenant_member_checkin": {
		"member_id": "tenant_member",
	},
	"tenant_member_notice_recipient": {
		"notice_id": "tenant_member_notice",
		"member_id": "tenant_member",
	},
	"monitor_alert_incident": {
		"rule_id": "monitor_alert_rule",
	},
	"monitor_alert_delivery": {
		"incident_id": "monitor_alert_incident",
	},
	"sms_send_log": {
		"template_id": "sms_template",
	},
	"config_environment": {
		"app_id": "config_app",
	},
	"config_cluster": {
		"environment_id": "config_environment",
	},
	"config_namespace": {
		"app_id":                  "config_app",
		"cluster_id":              "config_cluster",
		"current_release_id":      "config_release",
		"current_gray_release_id": "config_release",
	},
	"config_namespace_link": {
		"target_cluster_id":   "config_cluster",
		"source_namespace_id": "config_namespace",
	},
	"config_item": {
		"namespace_id": "config_namespace",
	},
	"config_release": {
		"namespace_id":    "config_namespace",
		"base_release_id": "config_release",
	},
	"config_instance": {
		"app_id":         "config_app",
		"environment_id": "config_environment",
	},
	"tenant_payment": {
		"order_id": "tenant_order",
	},
	"tenant_invoice": {
		"order_id": "tenant_order",
	},
	"tenant_refund": {
		"order_id": "tenant_order",
	},
	"tenant_contract": {
		"order_id": "tenant_order",
	},
	"agent_configuration": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_enrollment_ticket": {
		"runtime_environment_id": "agent_runtime_environment",
		"configuration_id":       "agent_configuration",
	},
	"agent_node": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_certificate_authority": {
		"runtime_environment_id": "agent_runtime_environment",
	},
	"agent_node_certificate": {
		"runtime_environment_id":   "agent_runtime_environment",
		"node_id":                  "agent_node",
		"certificate_authority_id": "agent_certificate_authority",
	},
	"agent_diagnostic_sample": {
		"runtime_environment_id": "agent_runtime_environment",
		"node_id":                "agent_node",
	},
	"job_definition": {
		"runtime_environment_id": "agent_runtime_environment",
		"dept_id":                "admin_dept",
	},
	"job_dependency": {
		"parent_job_id": "job_definition",
		"child_job_id":  "job_definition",
	},
	"job_execution": {
		"job_id":                 "job_definition",
		"runtime_environment_id": "agent_runtime_environment",
		"parent_execution_id":    "job_execution",
	},
	"job_execution_shard": {
		"execution_id":       "job_execution",
		"preferred_agent_id": "agent_node",
		"assigned_agent_id":  "agent_node",
	},
	"job_execution_attempt": {
		"execution_id": "job_execution",
		"shard_id":     "job_execution_shard",
		"agent_id":     "agent_node",
		"retry_of":     "job_execution_attempt",
	},
	"diagnostic_capture_chunk": {
		"capture_id": "diagnostic_capture",
	},
	"job_log_chunk": {
		"execution_id": "job_execution",
		"shard_id":     "job_execution_shard",
		"attempt_id":   "job_execution_attempt",
	},
	"job_alert_rule": {
		"job_id": "job_definition",
	},
	"job_alert_event": {
		"rule_id":      "job_alert_rule",
		"job_id":       "job_definition",
		"execution_id": "job_execution",
	},
}
