package tenancy

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestResolveTenantDataSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemaName, err := ResolveTenantDataSchema("", "")
		t.AssertNil(err)
		t.Assert(schemaName, "shared")

		schemaName, err = ResolveTenantDataSchema("isolated", "tenant_acme_01")
		t.AssertNil(err)
		t.Assert(schemaName, "tenant_acme_01")

		_, err = ResolveTenantDataSchema("isolated", "shared")
		t.AssertNE(err, nil)

		_, err = ResolveTenantDataSchema("invalid", "shared")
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
			t.Assert(IsTenantScopedTable(table), true)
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
			t.Assert(IsTenantScopedTable(table), true)
		}
	})
}

func TestTenantQualifiedTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		table, err := TenantQualifiedTable("shared", "admin_user")
		t.AssertNil(err)
		t.Assert(table, "shared.admin_user")

		table, err = TenantQualifiedTable("tenant_acme_01", "admin_user")
		t.AssertNil(err)
		t.Assert(table, "tenant_acme_01.admin_user")

		_, err = TenantQualifiedTable("tenant_bad;drop", "admin_user")
		t.AssertNE(err, nil)

		_, err = TenantQualifiedTable("shared", "public.tenant")
		t.AssertNE(err, nil)
	})
}

func TestTenantMetadataQueriesDoNotExposeMutableRules(t *testing.T) {
	tables := TenantScopedTableNames()
	if len(tables) == 0 {
		t.Fatal("tenant table whitelist must not be empty")
	}
	original := tables[0]
	tables[0] = "public.tenant"
	if !IsTenantScopedTable(original) || IsTenantScopedTable(tables[0]) || TenantScopedTableNames()[0] != original {
		t.Fatal("mutating the returned names must not change the whitelist")
	}
	for name, want := range map[string]bool{
		"tenant_acme_01":  true,
		"shared":          false,
		"public":          false,
		"tenant_bad;drop": false,
	} {
		if got := IsIsolatedTenantSchema(name); got != want {
			t.Fatalf("isolated schema %q=%t want %t", name, got, want)
		}
	}
}
