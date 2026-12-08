package system

import (
	"os"
	"strings"
	"testing"
)

func TestAccountValidityCoversAuthenticationAndSessionLifecycle(t *testing.T) {
	authSource := readAccountValiditySource(t, "auth/auth.go")
	userSource := readAccountValiditySource(t, "user/user.go")
	onlineSource := readAccountValiditySource(t, "session/online.go")
	middlewareSource := readAccountValiditySource(t, "../../middleware/permission.go")
	cmdSource := readAccountValiditySource(t, "../../router/admin/admin.go")

	if !strings.Contains(authSource, "AccountEffectiveStatusAt(") {
		t.Fatal("login must enforce account validity")
	}
	for _, snippet := range []string{"ValidateAccountValidityWindow", "ValidFrom", "ValidUntil", "BumpAdminSessionVersionTx", "CleanupAdminSessionCache"} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{"generateAccessToken", "capAccountLifetimeSeconds", "validUntil", "SessionMaxAge"} {
		if !strings.Contains(authSource, snippet) {
			t.Fatalf("authentication must cap the token and online-session lifetime by account validity: missing %q", snippet)
		}
	}
	if !strings.Contains(onlineSource, "ttl") || !strings.Contains(onlineSource, "redis.call('SET', KEYS[1], ARGV[1], 'EX', ttl)") {
		t.Fatal("online session must persist the already-capped lifetime atomically")
	}
	if !strings.Contains(middlewareSource, "func AccountGuard") ||
		!strings.Contains(middlewareSource, "AccountEffectiveStatusAt(") ||
		!strings.Contains(middlewareSource, "SessionVersionsMatch(") {
		t.Fatal("authenticated requests must enforce current account validity and database session version")
	}
	if !strings.Contains(cmdSource, "middleware.AccountGuard") {
		t.Fatal("account guard must be registered in the admin middleware chain")
	}
	authIndex := strings.Index(cmdSource, "group.Middleware(middleware.AdminAuth)")
	guardIndex := strings.Index(cmdSource, "group.Middleware(middleware.AccountGuard)")
	permissionIndex := strings.Index(cmdSource, "group.Middleware(middleware.Permission)")
	if authIndex < 0 || guardIndex < authIndex || permissionIndex < guardIndex {
		t.Fatal("all protected admin routes must validate the database session version before permission checks")
	}
}

func TestRoleValidityCoversPermissionAndManagementLifecycle(t *testing.T) {
	roleSource := readAccountValiditySource(t, "role/role.go")
	accessCodeSource := readAccountValiditySource(t, "access/access_code.go")

	for _, snippet := range []string{"ValidateRoleValidityWindow", "ValidFrom", "ValidUntil"} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role management lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"(r.valid_from IS NULL OR r.valid_from <= NOW())",
		"(r.valid_until IS NULL OR r.valid_until >= NOW())",
	} {
		if !strings.Contains(accessCodeSource, snippet) {
			t.Fatalf("role permission lifecycle is missing %q", snippet)
		}
	}
}

func TestManagementContractsDoNotExposeDerivedEffectiveStatus(t *testing.T) {
	for name, path := range map[string]string{
		"user API":           "../../../api/admin/system/user.go",
		"role API":           "../../../api/admin/system/role.go",
		"management model":   "../../model/admin_operations.go",
		"bulk export model":  "../../model/bulk_data.go",
		"controller mapping": "../../controller/admin/system/mapping.go",
		"user service":       "user/user.go",
		"role service":       "role/role.go",
		"export task":        "exporttask/export_task.go",
	} {
		source := readAccountValiditySource(t, path)
		for _, forbidden := range []string{"effectiveStatus", "EffectiveStatus", "effective_status"} {
			if strings.Contains(source, forbidden) {
				t.Fatalf("%s still exposes derived effective status through %q", name, forbidden)
			}
		}
	}

	for name, path := range map[string]string{
		"public schema":   "../../../manifest/sql/public.sql",
		"shared schema":   "../../../manifest/sql/shared.sql",
		"runtime OpenAPI": "../../router/admin-openapi.json",
		"generated docs":  "../../../../../docs/generated/admin-openapi.json",
	} {
		source := readAccountValiditySource(t, path)
		for _, forbidden := range []string{"effectiveStatus", "effective_status"} {
			if strings.Contains(source, forbidden) {
				t.Fatalf("%s still contains derived effective status through %q", name, forbidden)
			}
		}
	}
}

func readAccountValiditySource(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
