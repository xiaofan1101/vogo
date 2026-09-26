package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

type fakePatternSessionStore struct {
	result *gvar.Var
	doErr  error
	delErr error
}

func (s *fakePatternSessionStore) Do(_ context.Context, _ string, _ ...any) (*gvar.Var, error) {
	return s.result, s.doErr
}

func (s *fakePatternSessionStore) Del(_ context.Context, _ ...string) (int64, error) {
	return 0, s.delErr
}

func TestMemberSecurityMutationsRevokePortalSessions(t *testing.T) {
	source, err := os.ReadFile("member.go")
	if err != nil {
		t.Fatalf("read member.go: %v", err)
	}
	content := string(source)
	if count := strings.Count(content, "cleanupPortalMemberSessions("); count < 4 {
		t.Fatalf("member password, status and delete mutations must revoke portal sessions; found %d call sites", count)
	}
}

func TestMemberAvatarUploadSignsForTheResolvedTenant(t *testing.T) {
	source, err := os.ReadFile("member.go")
	if err != nil {
		t.Fatalf("read member.go: %v", err)
	}
	content := string(source)
	if !strings.Contains(content, "Attachment().SignUrlForTenant(ctx, tenantIdFromContext(ctx), attachmentId)") {
		t.Fatal("member avatar upload must sign outside request transactions using the resolved tenant")
	}
}

func TestPortalMemberSessionKeySeparatesTenantMemberAndSession(t *testing.T) {
	first := portalMemberSessionKey("tenant-a", 11, "session-1")
	cases := []string{
		portalMemberSessionKey("tenant-b", 11, "session-1"),
		portalMemberSessionKey("tenant-a", 12, "session-1"),
		portalMemberSessionKey("tenant-a", 11, "session-2"),
	}
	for _, current := range cases {
		if current == first {
			t.Fatalf("member session key collision: %q", current)
		}
	}
}

func TestMemberSessionAcceptsOnlyCurrentJSONContract(t *testing.T) {
	const password = `{"v":1,"sid":"session-1","method":"password"}`
	for _, tc := range []struct {
		name, stored, current string
		valid                 bool
	}{
		{"password", password, "session-1", true},
		{"social", `{"v":1,"sid":"session-1","method":"social","identity":7,"identityVersion":2,"provider":8,"sourceVersion":3,"appVersion":4}`, "session-1", true},
		{"sms", `{"v":1,"sid":"session-1","method":"sms","identity":7,"identityVersion":2,"sourceVersion":3}`, "session-1", true},
		{"plain session ID", "session-1", "session-1", false},
		{"JSON string", `"session-1"`, "session-1", false},
		{"empty storage", "", "session-1", false},
		{"empty token session", password, "", false},
		{"different session", password, "session-2", false},
		{"malformed JSON", `{"v":1`, "session-1", false},
		{"unsupported version", `{"v":2,"sid":"session-1","method":"password"}`, "session-1", false},
		{"missing version", `{"sid":"session-1","method":"password"}`, "session-1", false},
		{"unknown method", `{"v":1,"sid":"session-1","method":"unknown"}`, "session-1", false},
		{"password with source", `{"v":1,"sid":"session-1","method":"password","identity":7}`, "session-1", false},
		{"sms without identity", `{"v":1,"sid":"session-1","method":"sms"}`, "session-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, valid := decodeMemberSession(tc.stored, tc.current); valid != tc.valid {
				t.Fatalf("valid=%v want %v", valid, tc.valid)
			}
		})
	}
}

func TestPortalMemberSessionRejectsStaleDatabaseVersionEvenWhenRedisEntryRemains(t *testing.T) {
	_, sessionMatches := decodeMemberSession(`{"v":1,"sid":"session-1","method":"password"}`, "session-1")
	if !sessionMatches || !SessionVersionsMatch(3, 3) {
		t.Fatal("current database session version should accept the matching Redis session")
	}
	if sessionMatches && SessionVersionsMatch(4, 3) {
		t.Fatal("stale member token must be rejected even when its Redis session remains")
	}
	if sessionMatches && SessionVersionsMatch(0, 0) {
		t.Fatal("missing session version authority must fail closed")
	}
}

func TestPortalMemberSessionRevocationReturnsTheOriginalRedisError(t *testing.T) {
	ctx := context.Background()
	sentinel := errors.New("redis unavailable")

	if err := deleteRedisKeysByPatternWithStore(ctx, &fakePatternSessionStore{doErr: sentinel}, "portal:member:session:tenant-a:1:*"); err != sentinel {
		t.Fatalf("expected original scan error, got %v", err)
	}
	if err := deleteRedisKeysByPatternWithStore(ctx, &fakePatternSessionStore{
		result: gvar.New([]interface{}{"0", []string{"portal:member:session:tenant-a:1:s1"}}),
		delErr: sentinel,
	}, "portal:member:session:tenant-a:1:*"); err != sentinel {
		t.Fatalf("expected original delete error, got %v", err)
	}
}

func TestPortalProfileRequiresServerSideMemberSession(t *testing.T) {
	if _, err := Member().PortalProfile(context.Background(), nil); gerror.Code(err).Code() != consts.CodeNotLoggedIn {
		t.Fatalf("expected missing member session to be rejected, got %v", err)
	}
}
