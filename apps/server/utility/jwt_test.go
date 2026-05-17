package utility

import (
	"testing"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"
)

func TestAccessTokenCarriesSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateAccessToken(ctx, 1001, "tenant_a", "alice", []int64{1, 2}, "session-123")
		t.AssertNil(err)

		claims, err := ParseAccessToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.UserId, int64(1001))
		t.Assert(claims.TenantId, "tenant_a")
		t.Assert(claims.SessionId, "session-123")
	})
}

func TestRefreshTokenCarriesSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateRefreshToken(ctx, 1001, "tenant_a", "session-123")
		t.AssertNil(err)

		claims, err := ParseRefreshToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.Subject, "1001")
		t.Assert(claims.Audience[0], "tenant_a")
		t.Assert(claims.ID, "session-123")
	})
}

func TestMemberAccessTokenRoundTrip(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateMemberAccessToken(ctx, 11, "default", "alice", "session-1")
		t.AssertNil(err)
		t.AssertNE(token, "")

		claims, err := ParseMemberAccessToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.MemberId, int64(11))
		t.Assert(claims.TenantId, "default")
		t.Assert(claims.Username, "alice")
		t.Assert(claims.SessionId, "session-1")
		t.Assert(claims.Purpose, "member")
	})
}
