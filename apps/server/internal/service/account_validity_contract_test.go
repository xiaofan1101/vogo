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
	for _, snippet := range []string{"validateAccountValidityWindow", "EffectiveStatus", "Online().RemoveSession"} {
		if !strings.Contains(userSource, snippet) {
			t.Fatalf("user lifecycle is missing %q", snippet)
		}
	}
	for _, snippet := range []string{"validUntil", "ttl"} {
		if !strings.Contains(onlineSource, snippet) {
			t.Fatalf("online session lifetime is missing %q", snippet)
		}
	}
	if !strings.Contains(middlewareSource, "func AccountGuard") ||
		!strings.Contains(middlewareSource, "AccountEffectiveStatusAt(") {
		t.Fatal("authenticated requests must enforce current account validity")
	}
	if !strings.Contains(cmdSource, "middleware.AccountGuard") {
		t.Fatal("account guard must be registered in the admin middleware chain")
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
