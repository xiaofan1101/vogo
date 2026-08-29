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

func TestResolveRequestTenantIdRequiresHeaderToMatchToken(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tenantId, err := resolveRequestTenantId("saas", "tenant_a", "", "default")
		t.AssertNil(err)
		t.Assert(tenantId, "tenant_a")

		tenantId, err = resolveRequestTenantId("saas", "tenant_a", "tenant_a", "default")
		t.AssertNil(err)
		t.Assert(tenantId, "tenant_a")

		_, err = resolveRequestTenantId("saas", "tenant_a", "tenant_b", "default")
		t.AssertNE(err, nil)
	})
}

func TestResolveRequestTenantIdPrivateModeUsesDefaultTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tenantId, err := resolveRequestTenantId("private", "tenant_a", "tenant_b", "default")
		t.AssertNil(err)
		t.Assert(tenantId, "default")
	})
}

func TestShouldUseTenantTransactionSkipsLongLivedInboxStream(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/notice/inbox/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/admin/notice/inbox/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/job-center/executions/logs/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/admin/job-center/executions/logs/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/notice/inbox"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/notice/inbox/read"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/system/role/edit"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/system/user/edit"), true)
	})
}
