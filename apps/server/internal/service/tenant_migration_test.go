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
