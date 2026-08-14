package service

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildTenantSeedMenuAllowSetIncludesAncestors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []tenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
			{Id: 12, Pid: 11},
			{Id: 20, Pid: 0},
		}

		allowed := buildTenantSeedMenuAllowSet(rows, []int64{12})

		t.Assert(allowed[10], true)
		t.Assert(allowed[11], true)
		t.Assert(allowed[12], true)
		t.Assert(allowed[20], false)
	})
}

func TestBuildTenantSeedMenuAllowSetEmptyMeansNoMenu(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []tenantMenuSeedRow{
			{Id: 10, Pid: 0},
			{Id: 11, Pid: 10},
		}

		allowed := buildTenantSeedMenuAllowSet(rows, nil)

		t.Assert(len(allowed), 0)
	})
}

func TestBuildTenantSeedMenuAllowSetSupportsConfigCenterPackagePermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rows := []tenantMenuSeedRow{
			{Id: 1300, Pid: 0, Name: "ConfigCenter"},
			{Id: 1301, Pid: 1300, Name: "ConfigCenterConfig"},
			{Id: 13104, Pid: 1301, AuthCode: "config-center:item:edit"},
			{Id: 400, Pid: 0, Name: "Tenant"},
		}

		allowed := buildTenantSeedMenuAllowSet(rows, []int64{13104})

		t.Assert(allowed[1300], true)
		t.Assert(allowed[1301], true)
		t.Assert(allowed[13104], true)
		t.Assert(allowed[400], false)
	})
}

func TestValidateTenantId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateTenantId("tenant_a01"))
		t.AssertNE(validateTenantId("tenant';drop schema shared;--"), nil)
		t.AssertNE(validateTenantId("tenant-a"), nil)
		t.AssertNE(validateTenantId(""), nil)
	})
}

func TestNormalizeTenantHost(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeTenantHost("Acme.Example.com:443"), "acme.example.com")
		t.Assert(normalizeTenantHost(" acme.example.com "), "acme.example.com")
	})
}

func TestBuildTenantPublicConfigQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := buildTenantPublicConfigQuery("deleted_at IS NULL AND id = $1")

		t.Assert(strings.Contains(strings.ToLower(query), "limit 1"), false)
		t.Assert(strings.Contains(query, "deleted_at IS NULL AND id = $1"), true)
		t.Assert(strings.Contains(query, "to_jsonb(t)->>'system_name'"), true)
	})
}

func TestShouldFallbackTenantPublicConfigToDefault(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "127.0.0.1", sql.ErrNoRows), true)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("default", "127.0.0.1", sql.ErrNoRows), false)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "", sql.ErrNoRows), false)
		t.Assert(shouldFallbackTenantPublicConfigToDefault("", "127.0.0.1", fmt.Errorf("db error")), false)
	})
}

func TestEffectiveQuotaLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(effectiveQuotaLimit(10, nil), int64(10))

		override := int64(3)
		t.Assert(effectiveQuotaLimit(10, &override), int64(3))

		unlimited := int64(0)
		t.Assert(effectiveQuotaLimit(10, &unlimited), int64(0))
	})
}

func TestQuotaExceeded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quotaExceeded(0, 100, 1), false)
		t.Assert(quotaExceeded(10, 9, 1), false)
		t.Assert(quotaExceeded(10, 10, 1), true)
		t.Assert(quotaExceeded(10, 9, 2), true)
	})
}

func TestQuotaUsageLevel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(quotaUsageLevel(0, 99), "")
		t.Assert(quotaUsageLevel(100, 79), "")
		t.Assert(quotaUsageLevel(100, 80), "80")
		t.Assert(quotaUsageLevel(100, 90), "90")
		t.Assert(quotaUsageLevel(100, 100), "100")
		t.Assert(quotaUsageLevel(100, 150), "100")
	})
}

func TestResolveTenantDataSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemaName, err := resolveTenantDataSchema("", "")
		t.AssertNil(err)
		t.Assert(schemaName, "shared")

		schemaName, err = resolveTenantDataSchema("isolated", "tenant_acme_01")
		t.AssertNil(err)
		t.Assert(schemaName, "tenant_acme_01")

		_, err = resolveTenantDataSchema("isolated", "shared")
		t.AssertNE(err, nil)

		_, err = resolveTenantDataSchema("invalid", "shared")
		t.AssertNE(err, nil)
	})
}

func TestTenantScopedTablesIncludeFeatureTables(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, table := range []string{
			"admin_user",
			"admin_role",
			"admin_menu",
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
			"sys_dict_type",
			"sys_config",
			"sys_log",
			"sys_login_log",
			"sys_attachment",
			"sys_cron",
			"admin_notice",
			"gen_codes",
		} {
			_, ok := tenantScopedTableSet[table]
			t.Assert(ok, true)
		}
	})
}

func TestJobCenterTenantMigrationTablesStayTenantScoped(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(len(tenantJobCenterTables), 15)
		seen := map[string]bool{}
		for _, table := range tenantJobCenterTables {
			t.Assert(seen[table], false)
			seen[table] = true
			_, ok := tenantScopedTableSet[table]
			t.Assert(ok, true)
		}
	})
}

func TestTenantQualifiedTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		table, err := tenantQualifiedTable("shared", "admin_user")
		t.AssertNil(err)
		t.Assert(table, "shared.admin_user")

		table, err = tenantQualifiedTable("tenant_acme_01", "admin_user")
		t.AssertNil(err)
		t.Assert(table, "tenant_acme_01.admin_user")

		_, err = tenantQualifiedTable("tenant_bad;drop", "admin_user")
		t.AssertNE(err, nil)

		_, err = tenantQualifiedTable("shared", "public.tenant")
		t.AssertNE(err, nil)
	})
}
