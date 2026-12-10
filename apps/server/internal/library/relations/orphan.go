package relations

import (
	"sort"

	recyclecatalog "vogo/internal/library/recyclecatalog"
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
	// Historical 是历史引用（tenantHistoricalReferences）：父记录删除后子记录照样保留。不是历史引用的都是强关系，父表不支持
	// 软删除（物理删除）时也一样：删除父记录前要先处理还在的子记录。
	Historical bool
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
// init 里、登记租户表之后调用（之后只读，不加锁）。有引用关系指向这张表时，按「父记录必须有效」检查。表里引用别的表的列由
// RegisterGeneratedReference 登记。已登记的表不变。
func RegisterGeneratedSoftDeleteTable(table string) {
	if !tenancy.IsTenantScopedTable(table) {
		panic("generated soft-delete table " + table + " is not a registered tenant table")
	}
	tenantSoftDeleteTables[table] = true
}

// tenantHistoricalReferences 是历史引用：父记录软删除后子记录照样保留、照样显示。没列在这里的都是强关系：父表支持软删除时
// 要求父记录有效，删除父记录前的引用检查（RestrictDeletedDataChildrenTx）见到还有未删除的子记录就拦下。两种关系在回收站
// 永久删除父记录前都要检查（子记录还在就不能物理删除），父记录物理上不在了孤儿巡检都会报出。
//
// 怎么选：子记录记录的是已经发生的事（日志、流水、发送和执行记录、收件记录、已撤销的凭证、已用过或过期的票据），或是父记录
// 删除后自动失效、恢复后重新生效的授权映射，选历史引用；子记录是还在起作用的配置或业务数据（上级、所属分类、负责人、
// 正在用的等级），父记录删了它就指向一条无效的记录，选强关系。随父记录一起删、一起恢复的从属关系（deletedOwnedRelations）
// 不在这里，删除前的引用检查跳过它们。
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
	// 接入票据没有删除入口，过期、用过或撤销后按状态保留为历史；删除运行环境前由模块拦下还有效的票据
	// （agent.environment_has_tickets），恢复配置时撤销它没用过的票据。
	"agent_enrollment_ticket.configuration_id":       true,
	"agent_enrollment_ticket.runtime_environment_id": true,
	// 节点重新接入时旧证书只改为「已撤销」并保留，记下的签发机构是历史；启用中的证书由删除证书颁发机构前的模块检查拦下
	// （agent.ca_has_node_certificates）。
	"agent_node_certificate.certificate_authority_id": true,
	"config_release.namespace_id":                     true,
	"job_alert_event.execution_id":                    true,
	"job_alert_event.job_id":                          true,
	"job_alert_event.rule_id":                         true,
	"job_execution.job_id":                            true,
	"job_execution.runtime_environment_id":            true,
	"job_execution_attempt.agent_id":                  true,
	"job_execution_shard.assigned_agent_id":           true,
	"job_execution_shard.preferred_agent_id":          true,
	"monitor_alert_delivery.incident_id":              true,
	"monitor_alert_incident.rule_id":                  true,
	"sms_send_log.template_id":                        true,
	"sys_attachment_delete_queue.attachment_id":       true,
	"tenant_member_balance_log.member_id":             true,
	"tenant_member_checkin.member_id":                 true,
	"sys_login_log.user_id":                           true,
	"tenant_member_login_log.member_id":               true,
	"tenant_member_notice_recipient.member_id":        true,
	"tenant_member_points_log.member_id":              true,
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
				Historical:         tenantHistoricalReferences[childTable+"."+childColumn],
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

// ReferenceProtectedTables 是删除前必须做引用检查的租户表：回收站登记的租户资源（代码生成的模块可以引用它们），以及被强关系
// 引用的表（含代码生成的模块登记的引用）。RestrictDeletedDataChildrenTx 和开发时的仓库检查按这份清单，要在全部 init
// 登记完之后调用。
func ReferenceProtectedTables() map[string]bool {
	tables := map[string]bool{}
	for _, resource := range recyclecatalog.DeletedDataResources {
		if !resource.NoTenant && tenancy.IsTenantScopedTable(resource.Table) {
			tables[resource.Table] = true
		}
	}
	for _, relation := range TenantOrphanRelations() {
		if !relation.Historical {
			tables[relation.ParentTable] = true
		}
	}
	return tables
}
