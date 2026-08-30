package service

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSharedInitSQLBusinessTablesKeepSuitableCommonFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string][]string{
			"shared.cms_article": {"remark"},
			"shared.cms_block":   {"remark"},
			"shared.cms_page":    {"sort", "remark"},
			"shared.tenant_member": {
				"avatar_attachment_id",
				"user_id",
				"real_name",
				"birthday",
				"register_at",
				"register_ip",
			},
		}

		for table, fields := range tables {
			columns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", table)
			for _, field := range fields {
				t.Assert(columns[field], true)
			}
		}
	})
}

func TestSharedInitSQLMemberUserIDIsTenantScopedAndNotReusable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		t.Assert(strings.Contains(source, "CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (tenant_id, user_id);"), true)
		t.Assert(strings.Contains(source, "CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (user_id)"), false)
		t.Assert(strings.Contains(source, "CONSTRAINT chk_tenant_member_user_id_format CHECK"), true)
		t.Assert(strings.Contains(source, "user_id ~ '^[a-z0-9]{10}$'"), true)
		t.Assert(strings.Contains(source, "user_id ~ '[a-z]'"), true)
		t.Assert(strings.Contains(source, "user_id ~ '[0-9]'"), true)
	})
}

func TestSharedInitSQLContainsP0P1SecurityAndInboxSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		roleColumns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", "shared.admin_role")
		for _, field := range []string{"field_permissions", "is_builtin", "valid_from", "valid_until"} {
			t.Assert(roleColumns[field], true)
		}

		userColumns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", "shared.admin_user")
		for _, field := range []string{"notification_preferences", "valid_from", "valid_until"} {
			t.Assert(userColumns[field], true)
		}
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_role_validity CHECK"), true)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_role_superadmin CHECK"), true)
		t.Assert(strings.Contains(string(content), "COALESCE(data_scope, 0) = 1"), true)
		t.Assert(strings.Contains(string(content), "CREATE INDEX idx_admin_role_valid_from"), true)
		t.Assert(strings.Contains(string(content), "CREATE INDEX idx_admin_role_valid_until"), true)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_user_validity CHECK"), true)

		noticeColumns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", "shared.admin_notice")
		for _, field := range []string{"target_type", "target_ids", "published_at"} {
			t.Assert(noticeColumns[field], true)
		}

		recipientColumns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", "shared.admin_notice_recipient")
		for _, field := range []string{"notice_id", "user_id", "is_read", "read_at", "dismissed_at"} {
			t.Assert(recipientColumns[field], true)
		}
	})
}

func TestSharedInitSQLContainsTenantScopedSessionVersionAuthority(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		columns := initSQLTableColumns(t, "../../manifest/sql/shared.sql", "shared.auth_session_version")
		for _, column := range []string{"tenant_id", "principal_type", "principal_id", "version", "updated_at"} {
			if !columns[column] {
				t.Fatalf("auth_session_version missing column %s", column)
			}
		}
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		sql := string(content)
		for _, fragment := range []string{
			"CONSTRAINT auth_session_version_pkey PRIMARY KEY (tenant_id, principal_type, principal_id)",
			"CONSTRAINT chk_auth_session_version_principal_type CHECK (principal_type IN ('admin', 'member'))",
			"CONSTRAINT chk_auth_session_version_positive CHECK (version > 0)",
			"ALTER TABLE shared.auth_session_version ENABLE ROW LEVEL SECURITY;",
			"CREATE POLICY tenant_isolation_auth_session_version ON shared.auth_session_version",
		} {
			if !strings.Contains(sql, fragment) {
				t.Fatalf("shared.sql missing session authority contract %q", fragment)
			}
		}
	})
}

func TestSharedInitSQLSeedsExplicitPlatformAndTenantRoleIdentities(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		for _, expected := range []string{
			"(1, 'default', '超级管理员', 'superadmin', TRUE",
			"(2, 'default', '管理员', 'admin', TRUE",
			"(1, 'default', 'admin'",
			"(2, 'default', 'it'",
			"SELECT id + 1000000, tenant_id, 2, menu_id, created_at",
		} {
			t.Assert(strings.Contains(source, expected), true)
		}
		t.Assert(strings.Contains(source, "'超级管理员', 'super'"), false)
		t.Assert(strings.Contains(source, "'operator'"), false)

		tenantSource, err := os.ReadFile("tenant.go")
		t.AssertNil(err)
		t.Assert(strings.Contains(string(tenantSource), "consts.RoleCodeTenantAdmin"), true)
		t.Assert(strings.Contains(string(tenantSource), "IsBuiltin: true"), true)
	})
}

func TestSharedInitSQLRemovesRetiredMenusAndKeepsRequiredManagementEntries(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		t.Assert(strings.Contains(source, "'Workspace', '工作台'"), false)
		t.Assert(strings.Contains(source, "'About', '关于'"), false)
		t.Assert(strings.Contains(source, "'AppManagement', '应用管理'"), false)
		t.Assert(strings.Contains(source, "'TenantPaymentConfig', '支付配置'"), true)
		t.Assert(strings.Contains(source, "'AccountLockManagement', '账号锁定'"), true)
		for _, permission := range []string{
			"system:user:import", "system:user:export",
			"member:tenant-member:import", "member:tenant-member:export",
		} {
			t.Assert(strings.Contains(source, permission), true)
		}
	})
}

func TestInitSQLRemovesApplicationManagementSchemaAndQuota(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedContent, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		publicContent, err := os.ReadFile("../../manifest/sql/public.sql")
		t.AssertNil(err)

		sharedSource := string(sharedContent)
		for _, forbidden := range []string{
			"CREATE TABLE shared.sys_app",
			"tenant_isolation_sys_app",
			"'system:app:list'",
			"'system:app:add'",
			"'system:app:edit'",
			"'system:app:delete'",
			"'system:app:status'",
		} {
			t.Assert(strings.Contains(sharedSource, forbidden), false)
		}
		t.Assert(strings.Contains(string(publicContent), "max_apps"), false)
	})
}

func TestSharedInitSQLDefaultHomePathMatchesAnalyticsRoute(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		t.Assert(strings.Contains(source, "'tenant.defaultHomePath', '/analytics'"), true)
		t.Assert(strings.Contains(source, "'tenant.defaultHomePath', '/dashboard/analytics'"), false)
	})
}

func initSQLTableColumns(t *gtest.T, path string, table string) map[string]bool {
	content, err := os.ReadFile(path)
	t.AssertNil(err)

	pattern := regexp.MustCompile(`(?s)CREATE TABLE ` + regexp.QuoteMeta(table) + ` \((.*?)\n\);`)
	matches := pattern.FindStringSubmatch(string(content))
	t.Assert(len(matches), 2)

	columns := map[string]bool{}
	for _, line := range strings.Split(matches[1], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "CONSTRAINT ") {
			continue
		}
		name := strings.Trim(strings.Fields(line)[0], `"`)
		columns[name] = true
	}
	return columns
}
