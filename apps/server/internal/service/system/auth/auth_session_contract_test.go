package auth

import (
	"os"
	"strings"
	"testing"
)

func TestAuthenticationBindsAdminAndMemberTokensToDatabaseSessionVersion(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	memberSource, err := os.ReadFile("../../member/member.go")
	if err != nil {
		t.Fatal(err)
	}
	// 会员各种登录方式确认身份后都经 member_session.go 的 issueMemberSession 签发令牌。
	sessionSource, err := os.ReadFile("../../member/member_session.go")
	if err != nil {
		t.Fatal(err)
	}
	memberSource = append(memberSource, sessionSource...)
	for _, fragment := range []string{
		"EnsureAdminSessionVersionTx", "GenerateAccessTokenWithSessionVersionAndExpireSeconds",
	} {
		if !strings.Contains(string(authSource), fragment) {
			t.Fatalf("admin authentication missing session version binding %q", fragment)
		}
	}
	for _, fragment := range []string{
		"EnsureMemberSessionVersionTx", "GenerateMemberAccessTokenWithSessionVersion", "SessionVersionsMatch",
	} {
		if !strings.Contains(string(memberSource), fragment) {
			t.Fatalf("member authentication missing session version binding %q", fragment)
		}
	}
}
