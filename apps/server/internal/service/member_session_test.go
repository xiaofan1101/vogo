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

func TestPortalMemberSessionValueMustMatchTokenSession(t *testing.T) {
	if !portalMemberSessionValueMatches("session-1", "session-1") {
		t.Fatal("expected stored session to match the token session")
	}
	for _, tc := range []struct {
		stored  string
		current string
	}{
		{stored: "", current: "session-1"},
		{stored: "session-1", current: ""},
		{stored: "session-1", current: "session-2"},
	} {
		if portalMemberSessionValueMatches(tc.stored, tc.current) {
			t.Fatalf("unexpected session match for stored=%q current=%q", tc.stored, tc.current)
		}
	}
}

func TestPortalMemberSessionRejectsStaleDatabaseVersionEvenWhenRedisEntryRemains(t *testing.T) {
	if !portalMemberSessionValueMatches("session-1", "session-1") || !SessionVersionsMatch(3, 3) {
		t.Fatal("current database session version should accept the matching Redis session")
	}
	if portalMemberSessionValueMatches("session-1", "session-1") && SessionVersionsMatch(4, 3) {
		t.Fatal("stale member token must be rejected even when its Redis session remains")
	}
	if portalMemberSessionValueMatches("session-1", "session-1") && SessionVersionsMatch(0, 0) {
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
