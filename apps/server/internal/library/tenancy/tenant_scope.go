package tenancy

import (
	"context"
	"fmt"
	"regexp"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

type ScopeInfo struct {
	Id string `json:"id"`
}

// sharedSchema 是所有租户业务表所在的 schema，租户之间按 tenant_id + RLS 隔离。
const sharedSchema = "shared"

// tenantSearchPathSQL 把请求事务的表解析固定到共享 schema，平台表仍从 public 解析。
const tenantSearchPathSQL = "SET LOCAL search_path TO " + sharedSchema + ", public"

var tenantScopedTables = []string{
	"admin_identity_source",
	"admin_external_identity",
	"admin_employee",
	"admin_employee_department",
	"admin_identity_org_unit",
	"admin_identity_mapping",
	"admin_identity_role_grant",
	"admin_identity_sync_run",
	"admin_identity_sync_item",
	"admin_identity_ticket",

	"flow_definition",
	"flow_version",
	"flow_definition_role",
	"flow_instance",
	"flow_task",
	"flow_event",
	"flow_delegation",

	"open_api_registration",
	"open_api_token",
	"notification_channel",
	"notification_message_template",
	"notification_delivery",
	"admin_user",
	"auth_session_version",
	"admin_user_data_scope",
	"admin_role",
	"admin_user_role",
	"admin_menu",
	"admin_role_menu",
	"admin_role_dept",
	"admin_dept",
	"admin_post",
	"sys_dict_type",
	"sys_dict_data",
	"sys_config",
	"sys_config_change",
	"sys_log",
	"sys_login_log",
	"log_forward_target",
	"log_forward_cursor",
	"sys_attachment",
	"sys_attachment_delete_queue",
	"sys_attachment_chunk_upload",
	"sys_attachment_chunk_part",
	"sys_gallery_image",
	"sys_export_task",
	"sys_cron",
	"sys_cron_log",
	"admin_notice",
	"admin_notice_recipient",
	"monitor_request_bucket",
	"monitor_alert_rule",
	"monitor_alert_incident",
	"monitor_alert_delivery",
	"tenant_member_level",
	"tenant_member",
	"tenant_member_points_log",
	"tenant_member_login_log",
	"tenant_member_oauth_provider",
	"tenant_member_identity",
	"tenant_member_oauth_flow",
	"tenant_member_identity_event",
	"tenant_member_oauth_revoke_task",
	"tenant_member_qr_session",
	"tenant_member_phone_identity",
	"tenant_member_sms_challenge",
	"tenant_member_operation_grant",

	"tenant_member_group",
	"tenant_member_menu",
	"tenant_member_group_menu",
	"tenant_member_balance_log",
	"tenant_member_checkin",
	"tenant_member_notice",
	"tenant_member_notice_recipient",
	"sms_template",
	"sms_send_log",
	"cms_category",
	"cms_article",
	"gen_codes",
	"config_app",
	"config_environment",
	"config_cluster",
	"config_namespace",
	"config_namespace_link",
	"config_item",
	"config_release",
	"config_instance",
	"agent_runtime_environment",
	"agent_configuration",
	"agent_enrollment_ticket",
	"agent_node",
	"agent_certificate_authority",
	"agent_node_certificate",
	"agent_diagnostic_sample",
	"diagnostic_capture",
	"diagnostic_capture_chunk",
	"job_definition",
	"job_dependency",
	"job_execution",
	"job_execution_shard",
	"job_execution_attempt",
	"job_log_chunk",
	"job_alert_rule",
	"job_alert_event",
}

var tenantScopedTableSet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(tenantScopedTables))
	for _, table := range tenantScopedTables {
		result[table] = struct{}{}
	}
	return result
}()

// generatedTablePattern 是代码生成器接受的表名（与生成器的表名校验一致），登记的表名会拼进备份、导出和清理的 SQL。
var generatedTablePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// RegisterGeneratedTable 把代码生成器生成的模块的表加进租户业务表白名单，由生成的 service 在 init 里调用（之后只读，不加锁）。
// 租户备份、恢复、数据导出和租户数据清理都按白名单逐表处理，不登记的表这些操作会漏掉它的数据。已在白名单里的表（手写模块的表、
// 别的生成模块登记过的表）不重复加，名单原有的表和顺序不变。表是否真的是带 RLS 的租户表由生成器在生成前按数据库检查。
func RegisterGeneratedTable(table string) {
	if !generatedTablePattern.MatchString(table) {
		panic("invalid generated tenant table " + table)
	}
	if IsTenantScopedTable(table) {
		return
	}
	tenantScopedTables = append(tenantScopedTables, table)
	tenantScopedTableSet[table] = struct{}{}
}

// IsTenantScopedTable queries the whitelist without exposing its mutable storage.
func IsTenantScopedTable(table string) bool {
	_, ok := tenantScopedTableSet[table]
	return ok
}

func TenantScopedTableNames() []string {
	tables := make([]string, len(tenantScopedTables))
	copy(tables, tenantScopedTables)
	return tables
}

// TenantQualifiedTable 返回白名单内租户业务表在共享 schema 中的限定名。
func TenantQualifiedTable(table string) (string, error) {
	if !IsTenantScopedTable(table) {
		return "", fmt.Errorf("无效的租户数据表: %s", table)
	}
	return sharedSchema + "." + table, nil
}

// SetTenantScopeTx 在事务内设置可信租户上下文：RLS 使用的 app.tenant_id、共享 schema 的 search_path 和语句超时。
func SetTenantScopeTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantId); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tenantSearchPathSQL); err != nil {
		return err
	}
	return ApplyStatementTimeoutTx(ctx, tx)
}

func (s *sTenantScope) GetTenantScope(ctx context.Context, tenantId string) (ScopeInfo, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	tenantColumns := dao.Tenant.Columns()
	var scope ScopeInfo
	err := pgmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id).
		Where(tenantColumns.Id, tenantId).
		WhereNull(tenantColumns.DeletedAt).
		Scan(&scope)
	if err != nil && !pgmodel.IsNoRows(err) {
		return ScopeInfo{}, err
	}
	if scope.Id == "" {
		return ScopeInfo{}, inputerror.Invalid("tenant.not_found")
	}
	return scope, nil
}

// QualifiedTable 校验租户存在后返回租户业务表的限定名。
func (s *sTenantScope) QualifiedTable(ctx context.Context, tenantId, table string) (string, error) {
	if _, err := Service().GetTenantScope(ctx, tenantId); err != nil {
		return "", err
	}
	return TenantQualifiedTable(table)
}

func (s *sTenantScope) WithTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := Service().GetTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequired}, func(ctx context.Context, tx gdb.TX) error {
		if err := SetTenantScopeTx(ctx, tx, scope.Id); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func (s *sTenantScope) WithResolvedTenantContext(
	ctx context.Context,
	scope ScopeInfo,
	propagation gdb.Propagation,
	fn func(ctx context.Context, tx gdb.TX) error,
) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(ctx context.Context, tx gdb.TX) error {
		if err := SetTenantScopeTx(ctx, tx, scope.Id); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// WithNewTenantContext 始终开启独立的租户事务，用于外部副作用完成后的短时数据库收尾。
func (s *sTenantScope) WithNewTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := Service().GetTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := SetTenantScopeTx(ctx, tx, scope.Id); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func (s *sTenantScope) ListTenantScopes(ctx context.Context, enabledOnly bool) ([]ScopeInfo, error) {
	tenantColumns := dao.Tenant.Columns()
	var scopes []ScopeInfo
	scopeModel := pgmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id).
		WhereNull(tenantColumns.DeletedAt)
	if enabledOnly {
		scopeModel = scopeModel.Where(do.Tenant{Status: 1})
	}
	err := scopeModel.Order("id ASC").Scan(&scopes)
	if err != nil {
		return nil, err
	}
	if scopes == nil {
		scopes = []ScopeInfo{}
	}
	return scopes, nil
}

type sTenantScope struct{}

func Service() *sTenantScope { return &sTenantScope{} }
