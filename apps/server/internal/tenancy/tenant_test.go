package tenancy

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantSearchPathUsesTransactionLocalSharedSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(tenantSearchPathSQL, "SET LOCAL search_path TO shared, public")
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

func TestTenantQualifiedTable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		table, err := TenantQualifiedTable("admin_user")
		t.AssertNil(err)
		t.Assert(table, "shared.admin_user")

		_, err = TenantQualifiedTable("public.tenant")
		t.AssertNE(err, nil)

		_, err = TenantQualifiedTable("admin_user;drop")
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
}
