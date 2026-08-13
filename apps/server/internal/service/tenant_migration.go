package service

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

const (
	tenantInitialSchemaVersion   = "init"
	tenantJobCenterSchemaVersion = "20260813_job_center"
)

//go:embed migrations/job_center_schema.sql.tmpl
var jobCenterSchemaUpgradeSQL string

var migrationSchemaNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

var tenantJobCenterTables = []string{
	"job_executor_group",
	"job_agent",
	"job_definition",
	"job_dependency",
	"job_execution",
	"job_execution_shard",
	"job_execution_attempt",
	"job_log_chunk",
	"job_alert_rule",
	"job_alert_event",
}

type sTenantMigration struct{}

type jobCenterMenuDefinition struct {
	Id        int64
	Pid       int64
	Level     int
	TreePath  string
	Name      string
	Title     string
	Path      string
	Component string
	Icon      string
	Type      int
	AuthCode  string
	Redirect  string
	Sort      int
	Remark    any
}

var jobCenterMenus = []jobCenterMenuDefinition{
	{1500, 0, 1, "0/", "AgentManager", "Agent 管理", "/agent-manager", "#/views/agent-manager/index.vue", "lucide:network", 2, "", "", 4, nil},
	{15010, 1500, 2, "0/1500/", "AgentManagerConnectionList", "查看 Agent 连接", "", "", "", 3, "agent-manager:connection:list", "", 0, nil},
	{1400, 0, 1, "0/", "JobCenter", "任务中心", "/task-center", "", "lucide:workflow", 1, "", "/task-center/overview", 3, nil},
	{1401, 1400, 2, "0/1400/", "JobCenterOverview", "任务概览", "/task-center/overview", "#/views/task-center/overview/index.vue", "lucide:gauge", 2, "", "", 1, nil},
	{1402, 1400, 2, "0/1400/", "JobCenterJobs", "任务管理", "/task-center/jobs", "#/views/task-center/jobs/index.vue", "lucide:list-checks", 2, "", "", 2, nil},
	{1403, 1400, 2, "0/1400/", "JobCenterAgents", "执行器管理", "/task-center/agents", "#/views/task-center/agents/index.vue", "lucide:server-cog", 2, "", "", 3, nil},
	{1404, 1400, 2, "0/1400/", "JobCenterExecutions", "执行记录", "/task-center/executions", "#/views/task-center/executions/index.vue", "lucide:scroll-text", 2, "", "", 4, nil},
	{1405, 1400, 2, "0/1400/", "JobCenterAlerts", "告警规则", "/task-center/alerts", "#/views/task-center/alerts/index.vue", "lucide:bell-ring", 2, "", "", 5, nil},
	{14010, 1401, 3, "0/1400/1401/", "JobCenterOverviewView", "查看任务概览", "", "", "", 3, "job-center:overview:view", "", 0, nil},
	{14020, 1402, 3, "0/1400/1402/", "JobCenterJobList", "查看任务", "", "", "", 3, "job-center:job:list", "", 0, nil},
	{14021, 1402, 3, "0/1400/1402/", "JobCenterJobAdd", "新增任务", "", "", "", 3, "job-center:job:add", "", 1, nil},
	{14022, 1402, 3, "0/1400/1402/", "JobCenterJobEdit", "编辑任务", "", "", "", 3, "job-center:job:edit", "", 2, nil},
	{14023, 1402, 3, "0/1400/1402/", "JobCenterJobDelete", "删除任务", "", "", "", 3, "job-center:job:delete", "", 3, nil},
	{14024, 1402, 3, "0/1400/1402/", "JobCenterJobStatus", "启停任务", "", "", "", 3, "job-center:job:status", "", 4, nil},
	{14025, 1402, 3, "0/1400/1402/", "JobCenterJobTrigger", "触发任务", "", "", "", 3, "job-center:job:trigger", "", 5, nil},
	{14026, 1402, 3, "0/1400/1402/", "JobCenterJobCredential", "管理 API 触发凭证", "", "", "", 3, "job-center:job:credential", "", 6, nil},
	{14027, 1402, 3, "0/1400/1402/", "JobCenterJobScript", "管理脚本任务", "", "", "", 3, "job-center:job:script", "", 7, "允许在可信执行器组运行命令与脚本，属于高风险权限"},
	{14030, 1403, 3, "0/1400/1403/", "JobCenterAgentList", "查看执行器", "", "", "", 3, "job-center:agent:list", "", 0, nil},
	{14031, 1403, 3, "0/1400/1403/", "JobCenterAgentCredential", "管理 Agent 凭证", "", "", "", 3, "job-center:agent:credential", "", 1, nil},
	{14032, 1403, 3, "0/1400/1403/", "JobCenterAgentStatus", "启停 Agent", "", "", "", 3, "job-center:agent:status", "", 2, nil},
	{14033, 1403, 3, "0/1400/1403/", "JobCenterAgentDrain", "排空 Agent", "", "", "", 3, "job-center:agent:drain", "", 3, nil},
	{14034, 1403, 3, "0/1400/1403/", "JobCenterExecutorGroupManage", "管理执行器组", "", "", "", 3, "job-center:executor-group:manage", "", 4, nil},
	{14035, 1403, 3, "0/1400/1403/", "JobCenterAgentDelete", "删除 Agent", "", "", "", 3, "job-center:agent:delete", "", 5, nil},
	{14040, 1404, 3, "0/1400/1404/", "JobCenterExecutionList", "查看执行记录", "", "", "", 3, "job-center:execution:list", "", 0, nil},
	{14041, 1404, 3, "0/1400/1404/", "JobCenterExecutionCancel", "取消执行", "", "", "", 3, "job-center:execution:cancel", "", 1, nil},
	{14042, 1404, 3, "0/1400/1404/", "JobCenterExecutionRetry", "重试执行", "", "", "", 3, "job-center:execution:retry", "", 2, nil},
	{14050, 1405, 3, "0/1400/1405/", "JobCenterAlertList", "查看告警规则与投递记录", "", "", "", 3, "job-center:alert:list", "", 0, nil},
	{14051, 1405, 3, "0/1400/1405/", "JobCenterAlertManage", "管理告警规则与失败重试", "", "", "", 3, "job-center:alert:manage", "", 1, nil},
}

var tenantMigrationService = &sTenantMigration{}

func TenantMigration() *sTenantMigration {
	return tenantMigrationService
}

func (s *sTenantMigration) RecordInitialVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) error {
	if schemaName == "shared" {
		return nil
	}
	return s.recordVersionTx(ctx, tx, tenantId, schemaName, tenantInitialSchemaVersion)
}

// EnsureJobCenterSchema upgrades the shared/default deployment first, then
// existing isolated tenants. New isolated tenants already copy these tables in
// initIsolatedSchemaTx.
func (s *sTenantMigration) EnsureJobCenterSchema(ctx context.Context) error {
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := s.ensureJobCenterBaseSchemaTx(ctx, tx, "public", "shared"); err != nil {
			return err
		}
		return s.recordVersionTx(ctx, tx, "default", "shared", tenantJobCenterSchemaVersion)
	}); err != nil {
		return fmt.Errorf("升级 shared/default 任务中心 schema 失败: %w", err)
	}

	scopes, err := Tenant().listTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if normalizeTenantSchemaMode(scope.SchemaMode) != "isolated" {
			continue
		}
		schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
		if err != nil {
			return err
		}
		if err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			for _, table := range tenantJobCenterTables {
				qualified, err := tenantQualifiedTable(schemaName, table)
				if err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, fmt.Sprintf(
					"CREATE TABLE IF NOT EXISTS %s (LIKE shared.%s INCLUDING ALL)", qualified, table,
				)); err != nil {
					return fmt.Errorf("升级独立租户任务表 %s 失败: %w", table, err)
				}
				if table == "job_alert_event" {
					if _, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN receiver TYPE text", qualified)); err != nil {
						return fmt.Errorf("升级独立租户告警接收人字段失败: %w", err)
					}
				}
				if err = ensureTenantTableRLSTx(ctx, tx, schemaName, table); err != nil {
					return err
				}
			}
			return s.recordVersionTx(ctx, tx, scope.Id, schemaName, tenantJobCenterSchemaVersion)
		}); err != nil {
			return fmt.Errorf("升级租户 %s 的任务中心 schema 失败: %w", scope.Id, err)
		}
	}
	return nil
}

func (s *sTenantMigration) ensureJobCenterBaseSchemaTx(
	ctx context.Context,
	tx gdb.TX,
	publicSchema, sharedSchema string,
) error {
	if !migrationSchemaNamePattern.MatchString(publicSchema) || !migrationSchemaNamePattern.MatchString(sharedSchema) {
		return fmt.Errorf("无效的任务中心迁移 schema")
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('vogo_job_center_schema_20260813'))"); err != nil {
		return fmt.Errorf("获取任务中心迁移锁失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', 'default', true)"); err != nil {
		return err
	}

	upgradeSQL := strings.NewReplacer(
		"{{PUBLIC_SCHEMA}}", publicSchema,
		"{{SHARED_SCHEMA}}", sharedSchema,
	).Replace(jobCenterSchemaUpgradeSQL)
	if _, err := tx.ExecContext(ctx, upgradeSQL); err != nil {
		return fmt.Errorf("创建任务中心表、约束或索引失败: %w", err)
	}
	for _, table := range tenantJobCenterTables {
		if err := ensureTenantTableRLSTx(ctx, tx, sharedSchema, table); err != nil {
			return fmt.Errorf("配置 shared 任务表 %s 的租户隔离策略失败: %w", table, err)
		}
	}
	if err := s.seedJobCenterMenusTx(ctx, tx, sharedSchema); err != nil {
		return err
	}
	return nil
}

func (s *sTenantMigration) seedJobCenterMenusTx(ctx context.Context, tx gdb.TX, schemaName string) error {
	menuTable, err := tenantQualifiedTable(schemaName, "admin_menu")
	if err != nil {
		return err
	}
	roleTable, err := tenantQualifiedTable(schemaName, "admin_role")
	if err != nil {
		return err
	}
	roleMenuTable, err := tenantQualifiedTable(schemaName, "admin_role_menu")
	if err != nil {
		return err
	}

	for _, menu := range jobCenterMenus {
		var conflicts []struct {
			Id       int64  `json:"id"`
			TenantId string `json:"tenant_id"`
			Name     string `json:"name"`
		}
		if err = tx.Ctx(ctx).Raw(fmt.Sprintf(
			"SELECT id,tenant_id,name FROM %s WHERE id=$1 OR (tenant_id='default' AND name=$2) ORDER BY id", menuTable,
		), menu.Id, menu.Name).Scan(&conflicts); err != nil {
			return err
		}
		if len(conflicts) > 1 {
			return fmt.Errorf("任务中心菜单标识冲突: id=%d name=%s", menu.Id, menu.Name)
		}
		if len(conflicts) == 1 && (conflicts[0].Id != menu.Id || conflicts[0].TenantId != "default" || conflicts[0].Name != menu.Name) {
			return fmt.Errorf("任务中心菜单标识冲突: id=%d name=%s", menu.Id, menu.Name)
		}
		if len(conflicts) == 1 {
			continue
		}
		if _, err = tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s
				(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,redirect,
				 hide_in_menu,affix_tab,status,sort,remark,created_by,updated_by,deleted_by,created_at,updated_at,deleted_at)
			VALUES ($1,'default',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,
			        FALSE,FALSE,1,$13,$14,NULL,NULL,NULL,NOW(),NOW(),NULL)
		`, menuTable), menu.Id, menu.Pid, menu.Level, menu.TreePath, menu.Name, menu.Title, menu.Path,
			menu.Component, menu.Icon, menu.Type, menu.AuthCode, menu.Redirect, menu.Sort, menu.Remark); err != nil {
			return fmt.Errorf("写入任务中心菜单 %s 失败: %w", menu.Name, err)
		}
	}

	if _, err = tx.ExecContext(ctx, fmt.Sprintf(`
		WITH missing AS (
			SELECT r.tenant_id,r.id AS role_id,m.id AS menu_id
			  FROM %s r
			 CROSS JOIN %s m
			  LEFT JOIN %s rm
			    ON rm.tenant_id=r.tenant_id AND rm.role_id=r.id AND rm.menu_id=m.id
			 WHERE r.tenant_id='default' AND r.code IN ('superadmin','admin')
			   AND r.deleted_at IS NULL
			   AND m.tenant_id='default'
			   AND (m.name LIKE 'JobCenter%%' OR m.name LIKE 'AgentManager%%')
			   AND m.deleted_at IS NULL
			   AND rm.id IS NULL
		), base AS (
			SELECT COALESCE(MAX(id),0) AS max_id FROM %s
		), numbered AS (
			SELECT tenant_id,role_id,menu_id,ROW_NUMBER() OVER (ORDER BY role_id,menu_id) AS rn FROM missing
		)
		INSERT INTO %s (id,tenant_id,role_id,menu_id,created_at)
		SELECT base.max_id+numbered.rn,numbered.tenant_id,numbered.role_id,numbered.menu_id,NOW()
		  FROM numbered CROSS JOIN base
	`, roleTable, menuTable, roleMenuTable, roleMenuTable, roleMenuTable)); err != nil {
		return fmt.Errorf("补齐任务中心默认平台角色权限失败: %w", err)
	}
	return nil
}

func ensureTenantTableRLSTx(ctx context.Context, tx gdb.TX, schemaName, table string) error {
	qualified, err := tenantQualifiedTable(schemaName, table)
	if err != nil {
		return err
	}
	policyName := "tenant_isolation_" + table
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ENABLE ROW LEVEL SECURITY", qualified)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s FORCE ROW LEVEL SECURITY", qualified)); err != nil {
		return err
	}
	var policy struct {
		Exists bool `json:"exists"`
	}
	if err = tx.Ctx(ctx).Raw(`
		SELECT EXISTS (
			SELECT 1 FROM pg_policies
			 WHERE schemaname=$1 AND tablename=$2 AND policyname=$3
		) AS exists
	`, schemaName, table, policyName).Scan(&policy); err != nil {
		return err
	}
	if policy.Exists {
		return nil
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(
		"CREATE POLICY %s ON %s USING ((tenant_id)::text = current_setting('app.tenant_id', true)::text) WITH CHECK ((tenant_id)::text = current_setting('app.tenant_id', true)::text)",
		policyName, qualified,
	))
	return err
}

func (s *sTenantMigration) recordVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName, version string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO public.tenant_schema_version
			(tenant_id, schema_name, version, status, applied_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'success', NOW(), NOW(), NOW())
		ON CONFLICT (tenant_id)
		DO UPDATE SET schema_name = EXCLUDED.schema_name,
		              version = EXCLUDED.version,
		              status = 'success',
		              error = '',
		              applied_at = NOW(),
		              updated_at = NOW()
	`, tenantId, schemaName, version)
	return err
}
