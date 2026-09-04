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

func TestShouldUseTenantTransactionSkipsLongLivedInboxStream(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/notice/inbox/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/admin/notice/inbox/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/job-center/executions/logs/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/admin/job-center/executions/logs/stream"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/attachment/sign-url"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/attachment/upload"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/agent-manager/configurations/package"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/agent-manager/configurations/package-readiness"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/agent-manager/configurations/secrets/test"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/platform/commerce/refund/create"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/platform/commerce/payment/reconcile"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/dashboard/stats"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/monitor/info"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/platform/backup/download"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/platform/backup/restore"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/gen/execute"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/platform/gen/execute"), false)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/online/list"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/online/kick"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/auth/logout"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/cron/run"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/cron/log/retry"), false)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/system/cron-log/retry"), true)
		for _, path := range []string{
			"/api/v1/admin/user/edit",
			"/api/v1/admin/user/delete",
			"/api/v1/admin/user/status",
			"/api/v1/admin/user/reset-password",
			"/api/v1/admin/user/change-password",
			"/api/v1/admin/member/edit",
			"/api/v1/admin/member/delete",
			"/api/v1/admin/member/status",
			"/api/v1/admin/member/reset-password",
		} {
			t.Assert(shouldUseTenantTransaction("POST", path), false)
		}
		for _, request := range []struct {
			method string
			path   string
		}{
			{method: "GET", path: "/api/v1/admin/user/export"},
			{method: "POST", path: "/api/v1/admin/user/import"},
			{method: "GET", path: "/api/v1/admin/member/list"},
			{method: "GET", path: "/api/v1/admin/member/export"},
			{method: "POST", path: "/api/v1/admin/member/import"},
			{method: "POST", path: "/api/v1/admin/member/avatar/upload"},
		} {
			t.Assert(shouldUseTenantTransaction(request.method, request.path), false)
		}
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/platform/backup/download"), true)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/platform/backup/restore"), true)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/gen/execute"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/attachment/sign-url"), true)
		t.Assert(shouldUseTenantTransaction("GET", "/api/v1/admin/notice/inbox"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/notice/inbox/read"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/system/role/edit"), true)
		t.Assert(shouldUseTenantTransaction("POST", "/api/v1/admin/system/user/edit"), true)
	})
}

func TestShouldUseTenantTransactionSkipsAgentRuntimeSideEffects(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, request := range []struct {
			method string
			path   string
		}{
			{method: "GET", path: "/api/v1/admin/platform/agent-manager/gateway-certificate"},
			{method: "POST", path: "/api/v1/admin/platform/agent-manager/gateway-certificate/save"},
			{method: "POST", path: "/api/v1/admin/agent-manager/nodes/status"},
			{method: "POST", path: "/api/v1/admin/agent-manager/nodes/delete"},
		} {
			t.Assert(shouldUseTenantTransaction(request.method, request.path), false)
		}
	})
}
