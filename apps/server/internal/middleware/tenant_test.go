package middleware

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
)

func TestTenantIsolationLookupUsesDAOAndExcludesSoftDeletedTenant(t *testing.T) {
	source, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatalf("read tenant middleware: %v", err)
	}
	content := string(source)
	if !strings.Contains(content, `dbmodel.Public(ctx, dao.Tenant)`) {
		t.Fatal("tenant lookup must use the generated Tenant DAO")
	}
	if !strings.Contains(content, "WhereNull(tenantColumns.DeletedAt)") {
		t.Fatal("tenant lookup must explicitly exclude soft-deleted rows")
	}
	if strings.Contains(content, "tenantIsolationLookupSQL") {
		t.Fatal("tenant lookup must not keep a raw SQL CRUD query")
	}
}

func TestTenantResolverErrorsUseSafeCodesAndMessages(t *testing.T) {
	internalCause := errors.New("password=database-secret host=database.internal")
	tests := []struct {
		name        string
		err         error
		wantCode    int
		wantMessage string
	}{
		{name: "missing", err: tenantAccessError("租户不存在"), wantCode: consts.CodeNoPermission, wantMessage: "租户不存在"},
		{name: "expired", err: tenantAccessError("租户已过期，请续费后操作"), wantCode: consts.CodeNoPermission, wantMessage: "租户已过期，请续费后操作"},
		{name: "database", err: tenantResolverInternalError(context.Background(), "查询租户信息失败", internalCause), wantCode: consts.CodeDbError, wantMessage: "租户解析失败"},
		{name: "schema", err: tenantResolverInternalError(context.Background(), "解析租户 schema 失败", internalCause), wantCode: consts.CodeDbError, wantMessage: "租户解析失败"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if code := gerror.Code(test.err).Code(); code != test.wantCode {
				t.Fatalf("error code = %d, want %d", code, test.wantCode)
			}
			if got := gerror.Current(test.err).Error(); got != test.wantMessage {
				t.Fatalf("client message = %q, want %q", got, test.wantMessage)
			}
			if strings.Contains(test.err.Error(), "database-secret") {
				t.Fatalf("client error leaked internal cause: %v", test.err)
			}
		})
	}
}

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
