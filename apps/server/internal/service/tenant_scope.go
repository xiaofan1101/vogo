package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
)

type tenantScope struct {
	Id         string `json:"id"`
	SchemaMode string `json:"schema_mode"`
	SchemaName string `json:"schema_name"`
}

var tenantScopeSchemaPattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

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
	"flow_runtime",

	"open_api_group",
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
	"sys_log",
	"sys_login_log",
	"sys_attachment",
	"sys_attachment_delete_queue",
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
	"tenant_member_sms_config",
	"tenant_member_sms_challenge",
	"tenant_member_sms_budget",
	"tenant_member_operation_grant",

	"tenant_member_group",
	"tenant_member_menu",
	"tenant_member_group_menu",
	"tenant_member_balance_log",
	"tenant_member_checkin",
	"tenant_member_notice",
	"tenant_member_notice_recipient",
	"sms_template",
	"sms_variable",
	"sms_send_log",
	"cms_category",
	"cms_article",
	"cms_page",
	"cms_block",
	"gen_codes",
	"config_app",
	"config_environment",
	"config_cluster",
	"config_namespace",
	"config_namespace_link",
	"config_item",
	"config_release",
	"config_release_message",
	"config_access_key",
	"config_instance",
	"agent_runtime_environment",
	"agent_configuration",
	"agent_enrollment_ticket",
	"agent_node",
	"agent_certificate_authority",
	"agent_node_certificate",
	"agent_diagnostic_sample",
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

func normalizeTenantSchemaMode(schemaMode string) string {
	schemaMode = strings.TrimSpace(schemaMode)
	if schemaMode == "" {
		return "shared"
	}
	return schemaMode
}

func resolveTenantDataSchema(schemaMode, schemaName string) (string, error) {
	switch normalizeTenantSchemaMode(schemaMode) {
	case "shared":
		return "shared", nil
	case "isolated":
		if !tenantScopeSchemaPattern.MatchString(schemaName) {
			return "", fmt.Errorf("无效的租户 schema")
		}
		return schemaName, nil
	default:
		return "", fmt.Errorf("无效的租户 schema 模式")
	}
}

func tenantScopedTableNames() []string {
	tables := make([]string, len(tenantScopedTables))
	copy(tables, tenantScopedTables)
	return tables
}

func tenantQualifiedTable(schemaName, table string) (string, error) {
	if _, ok := tenantScopedTableSet[table]; !ok {
		return "", fmt.Errorf("无效的租户数据表: %s", table)
	}
	if schemaName != "shared" && !tenantScopeSchemaPattern.MatchString(schemaName) {
		return "", fmt.Errorf("无效的租户 schema")
	}
	return fmt.Sprintf("%s.%s", schemaName, table), nil
}

func tenantSearchPathSQL(schemaName string) string {
	return fmt.Sprintf("SET LOCAL search_path TO %s, public", schemaName)
}

func setTenantScopeTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) error {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantId); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tenantSearchPathSQL(schemaName))
	return err
}

func (s *sTenant) getTenantScope(ctx context.Context, tenantId string) (tenantScope, error) {
	tenantId = normalizeTenantId(tenantId)
	tenantColumns := dao.Tenant.Columns()
	var scope tenantScope
	err := dbmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id, tenantColumns.SchemaMode, tenantColumns.SchemaName).
		Where(tenantColumns.Id, tenantId).
		WhereNull(tenantColumns.DeletedAt).
		Scan(&scope)
	if err != nil && !isNoRowsError(err) {
		return tenantScope{}, err
	}
	if scope.Id == "" {
		return tenantScope{}, fmt.Errorf("租户不存在")
	}
	return scope, nil
}

func (s *sTenant) QualifiedTable(ctx context.Context, tenantId, table string) (string, error) {
	scope, err := s.getTenantScope(ctx, tenantId)
	if err != nil {
		return "", err
	}
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return "", err
	}
	return tenantQualifiedTable(schemaName, table)
}

func (s *sTenant) WithTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := s.getTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequired}, func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func (s *sTenant) withResolvedTenantContext(
	ctx context.Context,
	scope tenantScope,
	propagation gdb.Propagation,
	fn func(ctx context.Context, tx gdb.TX) error,
) error {
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}

	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: propagation}, func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// WithNewTenantContext 始终开启独立的租户事务，用于外部副作用完成后的短时数据库收尾。
func (s *sTenant) WithNewTenantContext(ctx context.Context, tenantId string, fn func(ctx context.Context, tx gdb.TX) error) error {
	scope, err := s.getTenantScope(ctx, tenantId)
	if err != nil {
		return err
	}
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func (s *sTenant) listTenantScopes(ctx context.Context, enabledOnly bool) ([]tenantScope, error) {
	tenantColumns := dao.Tenant.Columns()
	var scopes []tenantScope
	scopeModel := dbmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id, tenantColumns.SchemaMode, tenantColumns.SchemaName).
		WhereNull(tenantColumns.DeletedAt)
	if enabledOnly {
		scopeModel = scopeModel.Where(do.Tenant{Status: 1})
	}
	err := scopeModel.Order("id ASC").Scan(&scopes)
	if err != nil {
		return nil, err
	}
	if scopes == nil {
		scopes = []tenantScope{}
	}
	return scopes, nil
}
