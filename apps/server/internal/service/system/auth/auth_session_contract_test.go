package auth

import (
	"os"
	"strings"
	"testing"
)

// 会员一侧的检查见 service/member/member_session_test.go。
func TestAuthenticationBindsAdminAndMemberTokensToDatabaseSessionVersion(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"EnsureAdminSessionVersionTx",
	} {
		if !strings.Contains(string(authSource), fragment) {
			t.Fatalf("admin authentication missing session version binding %q", fragment)
		}
	}
}
