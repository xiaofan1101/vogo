package tenancy

import (
	"context"
	"regexp"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

type ScopeInfo struct {
	Id string `json:"id"`
}

// sharedSchema 是租户业务表的父表所在的 schema：父表按 tenant_id 分区，每个租户的分区在租户自己的 schema 里（见 tenant_partition.go），租户之间另按 RLS 隔离。
const sharedSchema = "shared"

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
	"open_api_app",
	"open_api_developer",
	"open_api_call_log",
	"open_api_usage_daily",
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
		return "", gerror.Newf("无效的租户数据表: %s", table)
	}
	return sharedSchema + "." + table, nil
}

// SetTenantScopeTx 同 EnterTenantScopeTx，不需要把记着写锁的上下文往下传时用。
func SetTenantScopeTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	_, err := EnterTenantScopeTx(ctx, tx, tenantId)
	return err
}

// EnterTenantScopeTx 在事务内设置可信租户上下文：RLS 使用的 app.tenant_id、指向本租户分区的 search_path 和语句超时。
// 要等维护的写事务在这里拿写锁并重查维护状态（见 maintenance_write_lock.go），返回的上下文记着这个事务已经拿着锁，
// 之后并入这个事务的租户事务不再重复加锁。等锁放在设语句超时之前：开启维护最多等 MaintenanceWriteWait，期间排在后面的
// 写请求跟着等，等完要么被拒、要么照常继续，不按请求的语句超时报内部错误。
func EnterTenantScopeTx(ctx context.Context, tx gdb.TX, tenantId string) (context.Context, error) {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantId); err != nil {
		return ctx, err
	}
	if _, err := tx.ExecContext(ctx, tenantSearchPathSQL(tenantId)); err != nil {
		return ctx, err
	}
	ctx, err := lockMaintenanceWriteTx(ctx, tx, tenantId)
	if err != nil {
		return ctx, err
	}
	return ctx, ApplyStatementTimeoutTx(ctx, tx)
}

// GetTenantScope 读出租户（不存在、已删除的拒绝）。WithTenantContext 开租户事务前都经过这里，会员门户、开放接口和后台
// 不走请求事务的接口改租户数据都要先开租户事务，所以租户在维护中时的写请求也在这里拒绝（见 rejectMaintenanceScope），
// 是否在维护中和租户行在同一条查询里带出。这里查过之后才开始的维护，由开租户事务时的写锁和重查拒绝（EnterTenantScopeTx）。
func GetTenantScope(ctx context.Context, tenantId string) (ScopeInfo, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	tenantColumns := dao.Tenant.Columns()
	var scope struct {
		ScopeInfo
		InMaintenance bool `json:"in_maintenance"`
	}
	err := pgmodel.Public(ctx, dao.Tenant).
		// 多个参数的 Fields 只保留表里有的列，会丢掉 EXISTS 表达式，所以拼成一个字符串。
		Fields(tenantColumns.Id+","+MaintenanceColumn("tenant.id")).
		Where(tenantColumns.Id, tenantId).
		WhereNull(tenantColumns.DeletedAt).
		Scan(&scope)
	if err != nil && !pgmodel.IsNoRows(err) {
		return ScopeInfo{}, err
	}
	if scope.Id == "" {
		return ScopeInfo{}, inputerror.Invalid("tenant.not_found")
	}
	if err := rejectMaintenanceScope(ctx, scope.InMaintenance); err != nil {
		return ScopeInfo{}, err
	}
	return scope.ScopeInfo, nil
}

// rejectMaintenanceScope 拒绝租户维护中的写请求，平台租户发起的请求除外：平台管理员对这个租户的平台操作（改套餐、重置管理员密码等）照常，
// 请求的租户是平台租户（后台的 TenantResolver 已按登录凭据设置）。会员门户、开放接口的请求不会是平台租户：平台租户不能恢复备份，
// 不会进入维护。
func rejectMaintenanceScope(ctx context.Context, inMaintenance bool) error {
	if bizctx.TenantID(ctx) == consts.DefaultTenantId {
		return nil
	}
	return RejectMaintenanceWrite(ctx, inMaintenance)
}

// QualifiedTable 校验租户存在后返回租户业务表的限定名。
func QualifiedTable(ctx context.Context, tenantId, table string) (string, error) {
	if _, err := GetTenantScope(ctx, tenantId); err != nil {
		return "", err
	}
	return TenantQualifiedTable(table)
}

func WithTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := GetTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequired}, func(ctx context.Context, tx gdb.TX) error {
		ctx, err := EnterTenantScopeTx(ctx, tx, scope.Id)
		if err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func WithResolvedTenantContext(
	ctx context.Context,
	scope ScopeInfo,
	propagation gdb.Propagation,
	fn func(ctx context.Context, tx gdb.TX) error,
) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(ctx context.Context, tx gdb.TX) error {
		ctx, err := EnterTenantScopeTx(ctx, tx, scope.Id)
		if err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// WithNewTenantContext 始终开启独立的租户事务，用于外部副作用完成后的短时数据库收尾。
func WithNewTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := GetTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		ctx, err := EnterTenantScopeTx(ctx, tx, scope.Id)
		if err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func ListTenantScopes(ctx context.Context, enabledOnly bool) ([]ScopeInfo, error) {
	return listTenantScopes(ctx, enabledOnly, false)
}

// listTenantScopes 列出没有删除的租户；enabledOnly 只要启用的，writableOnly 不要维护中的（见 ListWritableTenantScopes）。
func listTenantScopes(ctx context.Context, enabledOnly, writableOnly bool) ([]ScopeInfo, error) {
	tenantColumns := dao.Tenant.Columns()
	var scopes []ScopeInfo
	scopeModel := pgmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id).
		WhereNull(tenantColumns.DeletedAt)
	if enabledOnly {
		scopeModel = scopeModel.Where(do.Tenant{Status: 1})
	}
	if writableOnly {
		scopeModel = scopeModel.Where(NotInMaintenanceCondition("tenant.id"))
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
