package session

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/test/bizfixture"
)

// 登出按令牌里的会话版本做条件递增：令牌版本仍等于数据库权威版本时，权威版本加一并清掉该账号的全部在线会话；
// 同账号的旧令牌（版本已经落后，但它的在线标记还在）登出时，权威版本不动，只删它自己的在线标记。
// 不带版本条件递增的话，旧令牌登出会把版本再推一格、连同新登录的会话一起踢下线。
func TestLogoutAdvancesTheSessionVersionOnlyForTheCurrentTokenPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		defer CleanupAdminSessionCache(context.Background(), tenant, f.User)
		if _, err := EnsureAdminSessionVersionTx(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		if err := BumpAdminSessionVersionTx(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		for _, sessionId := range []string{"stale", "current"} {
			if err := New().SaveSession(ctx, tenant, f.User, sessionId, f.Username, "", "", "", onlineFixtureTTLSeconds, false); err != nil {
				return err
			}
		}
		assertVersion := func(want int64, when string) error {
			version, err := CurrentSessionVersionTx(ctx, tx, tenant, SessionPrincipalAdmin, f.User)
			if err != nil {
				return err
			}
			if version != want {
				t.Errorf("%s: session version %d, want %d", when, version, want)
			}
			return nil
		}

		if err := New().LogoutSession(ctx, tenant, f.User, "stale", 1); err != nil {
			return fmt.Errorf("stale logout: %w", err)
		}
		if err := assertVersion(2, "after the stale token logged out"); err != nil {
			return err
		}
		if active, err := New().MatchSession(ctx, tenant, f.User, "stale"); err != nil || active {
			t.Error("the stale token's own online marker must be removed")
		}
		if active, err := New().MatchSession(ctx, tenant, f.User, "current"); err != nil || !active {
			t.Error("a stale token logging out must not revoke the current session")
		}

		if err := New().LogoutSession(ctx, tenant, f.User, "current", 2); err != nil {
			return fmt.Errorf("current logout: %w", err)
		}
		if err := assertVersion(3, "after the current token logged out"); err != nil {
			return err
		}
		if active, err := New().MatchSession(ctx, tenant, f.User, "current"); err != nil || active {
			t.Error("the current token logging out must clear the account's online sessions")
		}
		return nil
	})
}
