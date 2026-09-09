package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestInitSQLMatchesCurrentRuntimeSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		sharedSQL := readInitSQL(t, "../../manifest/sql/shared.sql")

		requiredPublic := []string{
			"CREATE SCHEMA IF NOT EXISTS public",
			"CREATE TABLE public.config_access_key_locator",
			"CREATE TABLE public.agent_identity_locator",
			"CREATE TABLE public.job_trigger_identity_locator",
			"CREATE TABLE public.tenant",
			"CREATE TABLE public.tenant_package",
			"CREATE TABLE public.tenant_schema_version",
			"CREATE TABLE public.tenant_subscription",
			"CREATE TABLE public.tenant_order",
			"CREATE TABLE public.tenant_payment",
			"CREATE TABLE public.tenant_refund",
			"CREATE TABLE public.tenant_payment_reconcile",
			"CREATE TABLE public.tenant_backup_record",
			"CREATE TABLE public.platform_audit_log",
			"CREATE TABLE public.monitor_host_sample",
			"CREATE TABLE public.cron_distributed_lock",
			"INSERT INTO public.tenant",
		}
		for _, needle := range requiredPublic {
			t.Assert(strings.Contains(publicSQL, needle), true)
		}
		t.Assert(strings.Contains(publicSQL, "shared."), false)

		requiredShared := []string{
			"CREATE SCHEMA IF NOT EXISTS shared",
			"CREATE TABLE shared.admin_user",
			"CREATE TABLE shared.admin_role_dept",
			"CREATE TABLE shared.admin_user_data_scope",
			"CREATE TABLE shared.app_config",
			"CREATE TABLE shared.config_app",
			"CREATE TABLE shared.config_environment",
			"CREATE TABLE shared.config_cluster",
			"CREATE TABLE shared.config_namespace",
			"CREATE TABLE shared.config_namespace_link",
			"CREATE TABLE shared.config_item",
			"CREATE TABLE shared.config_release",
			"CREATE TABLE shared.config_release_message",
			"CREATE TABLE shared.config_access_key",
			"CREATE TABLE shared.config_instance",
			"CREATE TABLE shared.agent_runtime_environment",
			"CREATE TABLE shared.agent_configuration",
			"CREATE TABLE shared.agent_enrollment_ticket",
			"CREATE TABLE shared.agent_node",
			"CREATE TABLE shared.agent_certificate_authority",
			"CREATE TABLE shared.agent_node_certificate",
			"CREATE TABLE shared.agent_diagnostic_sample",
			"CREATE TABLE shared.job_definition",
			"CREATE TABLE shared.job_execution",
			"CREATE TABLE shared.job_execution_attempt",
			"CREATE TABLE shared.job_log_chunk",
			"data_center character varying(64) DEFAULT ''::character varying NOT NULL",
			"CREATE UNIQUE INDEX uk_config_instance_client ON shared.config_instance USING btree (tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip)",
			"CREATE TABLE shared.sys_log",
			"CREATE TABLE shared.sys_attachment_delete_queue",
			"CREATE TABLE shared.sys_cron_log",
			"CREATE TABLE shared.monitor_request_bucket",
			"CREATE TABLE shared.monitor_alert_rule",
			"CREATE TABLE shared.monitor_alert_incident",
			"CREATE TABLE shared.monitor_alert_delivery",
			"CREATE TABLE shared.sys_export_task",
			"CREATE TABLE shared.tenant_member",
			"CREATE TABLE shared.tenant_member_level",
			"CREATE TABLE shared.tenant_member_group",
			"CREATE TABLE shared.tenant_member_menu",
			"CREATE TABLE shared.tenant_member_balance_log",
			"CREATE TABLE shared.tenant_member_checkin",
			"CREATE TABLE shared.tenant_member_notice",
			"CREATE TABLE shared.sms_template",
			"CREATE TABLE shared.sms_variable",
			"CREATE TABLE shared.sms_send_log",
			"CREATE TABLE shared.cms_article",
			"CREATE TABLE shared.cms_block",
			"'admin'",
			"'tenant_expire_check'",
			"'attachment_delete_queue'",
			"'cleanExpiredLogs'",
			"'sms_send_recovery'",
			"'tenant_archive_purge'",
			"'orphan_integrity_scan'",
			"'member:tenant-member:list'",
			"'cms:article:list'",
			"'cms:page:list'",
			"'system:cron:log-list'",
			"'system:cron:log-retry'",
			"'system:cron:log-clear'",
			"'system:migration:list'",
			"'system:storage:list'",
			"'config-center:app:list'",
			"'config-center:release:publish'",
			"'config-center:access:manage'",
			"'job-center:job:list'",
			"'job-center:execution:retry'",
			"(1300, 'default', 0, 1, '0/', 'ConfigCenter', '配置中心', '/config-center'",
			"(1400, 'default', 0, 1, '0/', 'JobCenter', '任务中心', '/task-center'",
			"#/views/config-center/config/index.vue",
			"#/views/config-center/releases/index.vue",
			"#/views/config-center/access/index.vue",
			"#/views/task-center/overview/index.vue",
			"#/views/task-center/jobs/index.vue",
			"#/views/agent-manager/environments/index.vue",
			"#/views/agent-manager/nodes/index.vue",
			"#/views/agent-manager/configuration/index.vue",
			"#/views/agent-manager/diagnostics/index.vue",
			"#/views/task-center/executions/index.vue",
			"#/views/task-center/alerts/index.vue",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 1",
			"(300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 2",
			"(400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 3",
			"(600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 4",
			"(700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 5",
			"(500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 6",
			"(203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu'",
			"(503, 'default', 500, 2, '0/500/', 'VisualCodeGenerator', '可视化代码生成', '/dev/gen/visual', '#/views/dev/gen/visual.vue'",
			"(2096, 'default', 209, 3, '0/200/209/', 'CronLogList', '查看定时任务日志'",
			"(2097, 'default', 209, 3, '0/200/209/', 'CronLogRetry', '重试失败定时任务'",
			"(2098, 'default', 209, 3, '0/200/209/', 'CronLogClear', '清理定时任务日志'",
			"(11055, 'default', 1, 2096, NOW())",
			"(11056, 'default', 1, 2097, NOW())",
			"(11057, 'default', 1, 2098, NOW())",
			"(803, 'default', 200, 2, '0/200/', 'SystemMigration', '迁移状态', '/system/migration'",
			"(804, 'default', 200, 2, '0/200/', 'SystemStorage', '存储状态', '/system/storage'",
			"#/views/dev/gen/visual.vue",
			"#/views/system/migration/index.vue",
			"#/views/system/storage/index.vue",
			"#/views/monitor/overview/index.vue",
			"#/views/system/export-task/index.vue",
			"#/views/member/group/index.vue",
			"#/views/cms/docs/index.vue",
			"#/views/cms/page/index.vue",
			"#/views/notification-center/sms-template.vue",
			"ALTER TABLE shared.admin_role_dept ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE shared.admin_user_data_scope ENABLE ROW LEVEL SECURITY",
		}
		for _, needle := range requiredShared {
			t.Assert(strings.Contains(sharedSQL, needle), true)
		}
		t.Assert(strings.Contains(sharedSQL, "CREATE TABLE shared.sys_security_account_lock"), false)
		t.Assert(strings.Contains(sharedSQL, "chk_sys_attachment_delete_queue_locator CHECK (btrim(url) <> '')"), true)
		t.Assert(strings.Contains(sharedSQL, "public."), false)

		forbidden := []string{
			"'vben'",
			"'About', '关于'",
			"#/views/_core/about/index.vue",
			"CREATE TABLE shared.sys_oper_log",
			"CREATE TABLE shared.sys_app",
			"'AppManagement', '应用管理'",
			"'system:app:list'",
			"API测试",
			"invoke_target', 'test'",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 10",
			"(800, 'default', 0, 1, '0/', 'Ops', '运维管理'",
			"'OpsOverview'",
			"'OpsCronLog'",
			"'OpsMigration'",
			"'OpsStorage'",
			"'ops:cron-log:list'",
			"'ops:migration:list'",
			"'ops:storage:list'",
			"'运维总览'",
			"'ops:overview:list'",
			"'0/800/'",
			"'/ops/overview'",
			"(802, 'default', 200, 2, '0/200/', 'SystemCronLog'",
			"(8020, 'default', 209, 3, '0/200/209/', 'SystemCronLogList'",
			"(8021, 'default', 209, 3, '0/200/209/', 'SystemCronLogRetry'",
			"(8022, 'default', 209, 3, '0/200/209/', 'SystemCronLogClear'",
			"(13011, 'default', 1, 802, NOW())",
			"(13040, 'default', 1, 8020, NOW())",
			"(13043, 'default', 1, 8021, NOW())",
			"(13044, 'default', 1, 8022, NOW())",
			"'system:cron-log:list'",
			"'system:cron-log:retry'",
			"'system:cron-log:clear'",
			"'/system/cron-log'",
			"#/views/system/cron-log/index.vue",
			"'/monitor/cron-log'",
			"'/monitor/migration'",
			"'/monitor/storage'",
			"(14003, 'default', 3, 900, NOW())",
			"#/views/ops/",
			"#/views/monitor/cron-log/index.vue",
			"#/views/monitor/migration/index.vue",
			"#/views/monitor/storage/index.vue",
		}
		for _, needle := range forbidden {
			t.Assert(strings.Contains(publicSQL, needle), false)
			t.Assert(strings.Contains(sharedSQL, needle), false)
		}

		for _, table := range []string{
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
		} {
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" ENABLE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "ALTER TABLE shared."+table+" FORCE ROW LEVEL SECURITY"), true)
			t.Assert(strings.Contains(sharedSQL, "CREATE POLICY tenant_isolation_"+table), true)
		}
	})
}

func TestInitSQLDoesNotDestroyExistingDatabaseObjects(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, path := range []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		} {
			sql := strings.ToUpper(readInitSQL(t, path))
			for _, destructive := range []string{"DROP SCHEMA", "DROP TABLE", "TRUNCATE"} {
				t.Assert(strings.Contains(sql, destructive), false)
			}
		}
	})
}

func TestConfigAccessKeyLocatorContainsRoutingDataOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../manifest/sql/public.sql")
		re := regexp.MustCompile(`(?is)CREATE TABLE public\.config_access_key_locator\s*\((.*?)\);`)
		match := re.FindStringSubmatch(publicSQL)
		t.Assert(len(match), 2)

		definition := strings.ToLower(match[1])
		for _, column := range []string{"key_id", "tenant_id", "app_id", "environment_id", "status"} {
			t.Assert(strings.Contains(definition, column), true)
		}
		for _, forbidden := range []string{"secret", "hash", "value", "snapshot", "config_content"} {
			t.Assert(strings.Contains(definition, forbidden), false)
		}
	})
}

func readInitSQL(t *gtest.T, path string) string {
	raw, err := os.ReadFile(path)
	t.AssertNil(err)
	return string(raw)
}

func TestInitSQLDoesNotIgnoreOrOverwriteConflicts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, path := range []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		} {
			sql := strings.ToUpper(readInitSQL(t, path))

			t.Assert(strings.Contains(sql, "ON CONFLICT"), false)
			t.Assert(strings.Contains(sql, "DO UPDATE"), false)
			t.Assert(strings.Contains(sql, "DO NOTHING"), false)
		}
	})
}

func TestInitSQLSeedValuesDoNotContainDuplicateUniqueKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		uniqueKeys := map[string][][]string{
			"public.tenant":              {{"id"}, {"domain"}},
			"shared.admin_dept":          {{"id"}},
			"shared.sys_config":          {{"id"}, {"tenant_id", "key"}},
			"shared.admin_menu":          {{"id"}},
			"shared.admin_post":          {{"id"}, {"tenant_id", "code"}},
			"shared.admin_role":          {{"id"}, {"tenant_id", "code"}},
			"shared.admin_role_menu":     {{"id"}, {"tenant_id", "role_id", "menu_id"}},
			"shared.admin_user":          {{"id"}, {"tenant_id", "username"}},
			"shared.admin_user_role":     {{"id"}, {"tenant_id", "user_id", "role_id"}},
			"shared.cms_block":           {{"id"}, {"tenant_id", "page_slug", "code"}},
			"shared.cms_page":            {{"id"}, {"tenant_id", "slug"}},
			"shared.sys_cron":            {{"id"}},
			"shared.tenant_member_level": {{"id"}, {"tenant_id", "code"}},
		}

		for _, path := range []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		} {
			for _, block := range parseInitInsertBlocks(readInitSQL(t, path)) {
				keys, ok := uniqueKeys[block.table]
				if !ok {
					continue
				}
				for _, keyColumns := range keys {
					assertNoDuplicateSeedKey(t, block, keyColumns)
				}
			}
		}
	})
}

type initInsertBlock struct {
	table   string
	columns []string
	rows    [][]string
}

func parseInitInsertBlocks(sql string) []initInsertBlock {
	re := regexp.MustCompile(`(?is)INSERT\s+INTO\s+([a-z_]+\.[a-z_]+)\s*\(([^;]*?)\)\s*VALUES\s*(.*?);`)
	matches := re.FindAllStringSubmatch(sql, -1)
	blocks := make([]initInsertBlock, 0, len(matches))
	for _, match := range matches {
		block := initInsertBlock{
			table:   strings.ToLower(strings.TrimSpace(match[1])),
			columns: parseSQLColumns(match[2]),
		}
		for _, tuple := range parseSQLTuples(match[3]) {
			block.rows = append(block.rows, splitSQLTopLevel(tuple, ','))
		}
		blocks = append(blocks, block)
	}
	return blocks
}

func parseSQLColumns(raw string) []string {
	parts := strings.Split(raw, ",")
	columns := make([]string, 0, len(parts))
	for _, part := range parts {
		columns = append(columns, strings.ToLower(strings.TrimSpace(part)))
	}
	return columns
}

func parseSQLTuples(raw string) []string {
	var (
		tuples   []string
		start    int
		depth    int
		inString bool
	)
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			if ch == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					i++
					continue
				}
				inString = false
			}
			continue
		}
		switch ch {
		case '\'':
			inString = true
		case '(':
			if depth == 0 {
				start = i + 1
			}
			depth++
		case ')':
			depth--
			if depth == 0 {
				tuples = append(tuples, raw[start:i])
			}
		}
	}
	return tuples
}

func splitSQLTopLevel(raw string, sep byte) []string {
	var (
		parts    []string
		start    int
		depth    int
		inString bool
	)
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			if ch == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					i++
					continue
				}
				inString = false
			}
			continue
		}
		switch ch {
		case '\'':
			inString = true
		case '(':
			depth++
		case ')':
			depth--
		default:
			if ch == sep && depth == 0 {
				parts = append(parts, normalizeSQLSeedValue(raw[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, normalizeSQLSeedValue(raw[start:]))
	return parts
}

func normalizeSQLSeedValue(raw string) string {
	value := strings.TrimSpace(raw)
	if idx := strings.Index(value, "::"); idx > 0 {
		value = strings.TrimSpace(value[:idx])
	}
	if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
		value = strings.ReplaceAll(value[1:len(value)-1], "''", "'")
	}
	return strings.ToLower(strings.TrimSpace(value))
}

func assertNoDuplicateSeedKey(t *gtest.T, block initInsertBlock, keyColumns []string) {
	indexes := make([]int, 0, len(keyColumns))
	for _, keyColumn := range keyColumns {
		index := -1
		for i, column := range block.columns {
			if column == keyColumn {
				index = i
				break
			}
		}
		t.AssertNE(index, -1)
		indexes = append(indexes, index)
	}

	seen := map[string]bool{}
	for _, row := range block.rows {
		parts := make([]string, 0, len(indexes))
		for _, index := range indexes {
			t.AssertLT(index, len(row))
			parts = append(parts, row[index])
		}
		key := strings.Join(parts, "\x00")
		t.Assert(seen[key], false)
		seen[key] = true
	}
}

func TestCurrentInitSQLAndExplicitRoleMigrationAreSeparate(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var sqlFiles []string
		err := filepath.WalkDir("../..", func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".sql" {
				return nil
			}
			sqlFiles = append(sqlFiles, filepath.ToSlash(path))
			return nil
		})
		t.AssertNil(err)
		t.Assert(sqlFiles, []string{
			"../../manifest/sql/migrations/20260907_role_api_permissions.sql",
			"../../manifest/sql/migrations/20260908_enterprise_identity.sql",
			"../../manifest/sql/migrations/20260908_export_task_menu_title.sql",
			"../../manifest/sql/migrations/20260908_flow_center.sql",
			"../../manifest/sql/migrations/20260908_member_auth.sql",
			"../../manifest/sql/migrations/20260908_member_auth_public.sql",
			"../../manifest/sql/migrations/20260908_monitor_dashboard_menu_title.sql",
			"../../manifest/sql/migrations/20260908_notification_center.sql",
			"../../manifest/sql/migrations/20260908_notification_channels_expand.sql",
			"../../manifest/sql/migrations/20260908_open_api_management.sql",
			"../../manifest/sql/migrations/20260909_enterprise_identity_providers.sql",
			"../../manifest/sql/migrations/20260909_generic_federation.sql",
			"../../manifest/sql/migrations/20260909_member_login_menu_titles.sql",
			"../../manifest/sql/migrations/20260909_member_sms_rules.sql",
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		})

		initMatches, err := filepath.Glob("../../manifest/sql/*.sql")
		t.AssertNil(err)
		t.Assert(initMatches, []string{
			"../../manifest/sql/public.sql",
			"../../manifest/sql/shared.sql",
		})

		migrationMatches, err := filepath.Glob("../../manifest/migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(migrationMatches), 0)

		tenantMigrationMatches, err := filepath.Glob("../../manifest/tenant_migrations/*.sql")
		t.AssertNil(err)
		t.Assert(len(tenantMigrationMatches), 0)
	})
}
