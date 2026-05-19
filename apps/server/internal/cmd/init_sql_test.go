package cmd

import (
	"os"
	"path/filepath"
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
			"CREATE TABLE shared.sys_log",
			"CREATE TABLE shared.sys_attachment_delete_queue",
			"CREATE TABLE shared.sys_cron_log",
			"CREATE TABLE shared.sys_app",
			"CREATE TABLE shared.tenant_member",
			"CREATE TABLE shared.tenant_member_level",
			"CREATE TABLE shared.cms_article",
			"CREATE TABLE shared.cms_block",
			"'admin'",
			"'tenant_expire_check'",
			"'attachment_delete_queue'",
			"'member:tenant-member:list'",
			"'cms:article:list'",
			"'ops:cron-log:list'",
			"'ops:migration:list'",
			"'ops:storage:list'",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 14",
			"(203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu'",
			"(503, 'default', 500, 2, '0/500/', 'VisualCodeGenerator', '可视化代码生成', '/dev/gen/visual', '#/views/dev/gen/visual.vue'",
			"(802, 'default', 200, 2, '0/200/', 'SystemCronLog', '任务日志', '/system/cron-log'",
			"(803, 'default', 200, 2, '0/200/', 'SystemMigration', '迁移状态', '/system/migration'",
			"(804, 'default', 200, 2, '0/200/', 'SystemStorage', '存储状态', '/system/storage'",
			"(900, 'default', 0, 1, '0/', 'About', '关于', '/about', '#/views/_core/about/index.vue'",
			"(14001, 'default', 1, 900, NOW())",
			"(14002, 'default', 2, 900, NOW())",
			"#/views/dev/gen/visual.vue",
			"#/views/system/cron-log/index.vue",
			"#/views/system/migration/index.vue",
			"#/views/system/storage/index.vue",
		}
		for _, needle := range requiredShared {
			t.Assert(strings.Contains(sharedSQL, needle), true)
		}
		t.Assert(strings.Contains(sharedSQL, "public."), false)

		forbidden := []string{
			"'vben'",
			"CREATE TABLE shared.sys_oper_log",
			"API测试",
			"invoke_target', 'test'",
			"(200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 10",
			"(800, 'default', 0, 1, '0/', 'Ops', '运维管理'",
			"'OpsOverview'",
			"'OpsCronLog'",
			"'OpsMigration'",
			"'OpsStorage'",
			"'运维总览'",
			"'ops:overview:list'",
			"'0/800/'",
			"'/ops/overview'",
			"'/monitor/overview'",
			"'/monitor/cron-log'",
			"'/monitor/migration'",
			"'/monitor/storage'",
			"(14003, 'default', 3, 900, NOW())",
			"#/views/ops/",
			"#/views/monitor/overview/index.vue",
			"#/views/monitor/cron-log/index.vue",
			"#/views/monitor/migration/index.vue",
			"#/views/monitor/storage/index.vue",
		}
		for _, needle := range forbidden {
			t.Assert(strings.Contains(publicSQL, needle), false)
			t.Assert(strings.Contains(sharedSQL, needle), false)
		}
	})
}

func readInitSQL(t *gtest.T, path string) string {
	raw, err := os.ReadFile(path)
	t.AssertNil(err)
	return string(raw)
}

func TestOnlyCurrentInitSQLIsKeptForDevelopment(t *testing.T) {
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
