package tenancy

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// 租户事务先找本租户 schema 里的分区，再找 shared 下的父表和 public 的平台表；schema 名由租户号算出，与数据库函数的算法相同。
func TestTenantSearchPathPutsTheTenantPartitionsFirst(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(TenantSchema("acme"), "t_822b33ad87c148a0")
		t.Assert(TenantSchema("default"), "t_37a8eec1ce19687d")
		t.Assert(tenantSearchPathSQL("acme"), `SET LOCAL search_path TO "t_822b33ad87c148a0", shared, public, pg_temp`)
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

// 代码生成的模块在 init 里登记自己的表：新表加进白名单（备份、导出、清理才会带上它的数据），已有的表不重复加，名单原有的
// 表和顺序不变；不是合法表名的值拒绝，免得拼进 SQL。
func TestGeneratedTablesJoinTheWhitelistWithoutDuplicates(t *testing.T) {
	before := TenantScopedTableNames()
	t.Cleanup(func() {
		tenantScopedTables = before
		delete(tenantScopedTableSet, "demo_generated_item")
	})

	RegisterGeneratedTable("admin_post")
	RegisterGeneratedTable("demo_generated_item")
	RegisterGeneratedTable("demo_generated_item")
	after := TenantScopedTableNames()
	if len(after) != len(before)+1 || after[len(after)-1] != "demo_generated_item" || !IsTenantScopedTable("demo_generated_item") {
		t.Fatalf("whitelist after registration = %v", after[len(before)-1:])
	}
	for index, table := range before {
		if after[index] != table {
			t.Fatalf("registration changed the existing whitelist at %d: %s -> %s", index, table, after[index])
		}
	}
	for _, invalid := range []string{"", "public.tenant", "Demo", "demo;drop"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("invalid table name %q was registered", invalid)
				}
			}()
			RegisterGeneratedTable(invalid)
		}()
	}
}
