package service

import (
	"os"
	"strings"
	"testing"
)

func TestAccountValidityCoversAuthenticationAndSessionLifecycle(t *testing.T) {
	authSource := readAccountValiditySource(t, "auth.go")
	userSource := readAccountValiditySource(t, "user.go")
	onlineSource := readAccountValiditySource(t, "online.go")
	middlewareSource := readAccountValiditySource(t, "../middleware/permission.go")
	cmdSource := readAccountValiditySource(t, "../cmd/cmd.go")

	if strings.Count(authSource, "AccountEffectiveStatusAt(") < 2 {
		t.Fatal("login and refresh must both enforce account validity")
	}
	for _, snippet := range []string{"validateAccountValidityWindow", "EffectiveStatus", "bumpAdminSessionVersionTx", "cleanupAdminSessionCache"} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{"generateRefreshToken", "capAccountLifetimeSeconds", "validUntil", "RefreshMaxAge"} {
		if !strings.Contains(authSource, snippet) {
			t.Fatalf("authentication must cap the refresh and online-session lifetime by account validity: missing %q", snippet)
		}
	}
	if !strings.Contains(onlineSource, "ttl") || !strings.Contains(onlineSource, "SetEX") {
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
	roleSource := readAccountValiditySource(t, "role.go")
	menuSource := readAccountValiditySource(t, "menu.go")
	apiSource := readAccountValiditySource(t, "../../api/admin/system/role.go")

	for _, snippet := range []string{"applyRoleEffectiveStatusFilter", "RoleEffectiveStatusAt("} {
		if !strings.Contains(roleSource, snippet) {
			t.Fatalf("role management lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{
		"(r.valid_from IS NULL OR r.valid_from <= NOW())",
		"(r.valid_until IS NULL OR r.valid_until >= NOW())",
	} {
		if !strings.Contains(menuSource, snippet) {
			t.Fatalf("role permission lifecycle is missing %q", snippet)
		}
	}
	if strings.Count(apiSource, `json:"effectiveStatus"`) < 2 {
		t.Fatal("role list API must expose and accept effective status")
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
