package relations

import (
	"sort"

	"vogo/internal/library/tenancy"
)

type TenantOrphanRelation struct {
	ChildTable         string
	ChildColumn        string
	ParentTable        string
	ParentColumn       string
	TextReference      bool
	ChildSoftDelete    bool
	ParentMustBeActive bool
}

var tenantSoftDeleteTables = map[string]bool{
	"admin_user_role": true, "admin_user_data_scope": true, "admin_role_menu": true, "admin_role_dept": true,
	"admin_dept": true, "admin_menu": true, "admin_notice": true, "admin_notice_recipient": true,
	"admin_post": true, "admin_role": true, "admin_user": true,
	"agent_certificate_authority": true, "agent_configuration": true,
	"agent_enrollment_ticket": true, "agent_node": true, "agent_node_certificate": true,
	"agent_runtime_environment": true, "cms_article": true, "cms_category": true,
	"config_app": true, "config_cluster": true, "config_environment": true,
	"config_item": true, "config_namespace": true, "config_namespace_link": true,
	"gen_codes": true, "job_alert_event": true, "job_alert_rule": true,
	"job_definition": true, "job_dependency": true, "job_execution": true,
	"job_execution_attempt": true, "job_execution_shard": true, "job_log_chunk": true,
	"monitor_alert_incident": true, "monitor_alert_rule": true, "sms_template": true,
	"sys_attachment": true, "sys_config": true, "sys_cron": true,
	"sys_dict_data": true, "sys_dict_type": true, "sys_export_task": true,
	"tenant_member": true, "tenant_member_group": true, "tenant_member_group_menu": true,
	"tenant_member_level": true, "tenant_member_menu": true, "tenant_member_notice": true,
	"tenant_member_notice_recipient": true,
}

// RegisterGeneratedSoftDeleteTable 登记代码生成器生成的模块的表支持软删除（生成的表都有 deleted_at），由生成的 service 在
// init 里、登记租户表之后调用（之后只读，不加锁）。以后有引用关系指向这张表时，按「父记录必须有效」检查。生成器不知道表里
// 哪些列引用别的表，引用关系（TenantRestoreReferenceColumns）仍要手写登记。已登记的表不变。
func RegisterGeneratedSoftDeleteTable(table string) {
	if !tenancy.IsTenantScopedTable(table) {
		panic("generated soft-delete table " + table + " is not a registered tenant table")
	}
	tenantSoftDeleteTables[table] = true
}

// tenantHistoricalReferences lists snapshot/history relations whose parent may be soft-deleted.
// Every relation not listed here is a strong relation and requires an active parent when that
// parent supports soft deletion. Physical parent loss is still reported for both relation kinds.
var tenantHistoricalReferences = map[string]bool{
	"admin_external_identity.user_id":                true,
	"admin_employee.primary_dept_id":                 true,
	"admin_employee.user_id":                         true,
	"admin_employee_department.dept_id":              true,
	"admin_identity_org_unit.dept_id":                true,
	"admin_identity_mapping.role_id":                 true,
	"admin_identity_role_grant.role_id":              true,
	"admin_identity_role_grant.user_id":              true,
	"admin_notice_recipient.user_id":                 true,
	"agent_diagnostic_sample.node_id":                true,
	"agent_diagnostic_sample.runtime_environment_id": true,
	"config_release.namespace_id":                    true,
	"job_alert_event.execution_id":                   true,
	"job_alert_event.job_id":                         true,
	"job_alert_event.rule_id":                        true,
	"job_execution.job_id":                           true,
	"job_execution.runtime_environment_id":           true,
	"job_execution_attempt.agent_id":                 true,
	"job_execution_shard.assigned_agent_id":          true,
	"job_execution_shard.preferred_agent_id":         true,
	"monitor_alert_delivery.incident_id":             true,
	"monitor_alert_incident.rule_id":                 true,
	"sms_send_log.template_id":                       true,
	"sys_attachment_delete_queue.attachment_id":      true,
	"tenant_member_balance_log.member_id":            true,
	"tenant_member_checkin.member_id":                true,
	"sys_login_log.user_id":                          true,
	"tenant_member_login_log.member_id":              true,
	"tenant_member_notice_recipient.member_id":       true,
	"tenant_member_points_log.member_id":             true,
}

func TenantOrphanParentMustBeActive(childTable, childColumn, parentTable string) bool {
	if !tenantSoftDeleteTables[parentTable] {
		return false
	}
	return !tenantHistoricalReferences[childTable+"."+childColumn]
}

func TenantOrphanRelations() []TenantOrphanRelation {
	relations := make([]TenantOrphanRelation, 0)
	for childTable, columns := range TenantRestoreReferenceColumns {
		if !tenancy.IsTenantScopedTable(childTable) {
			continue
		}
		for childColumn, parentTable := range columns {
			if childTable == "notification_delivery" || FlowSnapshotReferences[childTable+"."+childColumn] || managedAPIRevocableReferences[childTable+"."+childColumn] {
				continue
			}
			if !tenancy.IsTenantScopedTable(parentTable) {
				continue
			}
			relations = append(relations, TenantOrphanRelation{
				ChildTable: childTable, ChildColumn: childColumn, ParentTable: parentTable,
				ChildSoftDelete:    tenantSoftDeleteTables[childTable],
				ParentMustBeActive: TenantOrphanParentMustBeActive(childTable, childColumn, parentTable),
			})
		}
	}
	relations = append(relations, TenantOrphanRelation{
		ChildTable: "sys_dict_data", ChildColumn: "dict_type", ParentTable: "sys_dict_type", ParentColumn: "type", TextReference: true,
		ChildSoftDelete: true, ParentMustBeActive: true,
	})
	sort.Slice(relations, func(i, j int) bool {
		left := relations[i].ChildTable + "." + relations[i].ChildColumn
		right := relations[j].ChildTable + "." + relations[j].ChildColumn
		return left < right
	})
	return relations
}
