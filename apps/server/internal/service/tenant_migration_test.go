package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantInitialSchemaVersionUsesInitSnapshot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(tenantInitialSchemaVersion, "init")
	})
}

func TestAgentAndJobTablesAreCreatedOnlyFromCurrentSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(len(tenantJobCenterTables), 15)
		for _, table := range []string{
			"agent_runtime_environment", "agent_configuration", "agent_enrollment_ticket", "agent_node",
			"agent_certificate_authority", "agent_node_certificate", "agent_diagnostic_sample",
		} {
			_, ok := tenantScopedTableSet[table]
			t.Assert(ok, true)
		}
	})
}
