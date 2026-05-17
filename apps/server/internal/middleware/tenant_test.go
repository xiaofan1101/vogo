package middleware

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestResolveTenantSearchPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemaName, err := resolveTenantSearchPath("shared", "shared")
		t.AssertNil(err)
		t.Assert(schemaName, "shared")

		schemaName, err = resolveTenantSearchPath("isolated", "tenant_acme_01")
		t.AssertNil(err)
		t.Assert(schemaName, "tenant_acme_01")

		_, err = resolveTenantSearchPath("isolated", "tenant_bad;drop")
		t.AssertNE(err, nil)

		_, err = resolveTenantSearchPath("invalid", "shared")
		t.AssertNE(err, nil)
	})
}

func TestBuildSearchPathSQLUsesTransactionLocalScope(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(buildSearchPathSQL("shared"), "SET LOCAL search_path TO shared, public")
		t.Assert(buildSearchPathSQL("tenant_acme_01"), "SET LOCAL search_path TO tenant_acme_01, public")
	})
}
