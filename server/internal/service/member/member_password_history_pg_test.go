package member

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/token"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 会员修改密码与后台共用历史密码检查个数（这里设为 4，含当前密码）：最近用过的密码不能再用，更早的可以。
func TestPortalChangePasswordRejectsRecentlyUsedPasswordsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", snowflake.GenID()%250)})
	// 历史密码默认不检查（新装系统偏宽松），这里让平台检查最近 4 个，测试结束恢复默认。
	platform := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Values: map[string]string{systemconfig.PasswordHistoryCountKey: "4"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := systemconfig.New().UpdateSettings(platform, model.ConfigUpdateInput{Reset: []string{systemconfig.PasswordHistoryCountKey}}); err != nil {
			t.Errorf("restore password history count: %v", err)
		}
	})
	const first = "Member-History-1!"
	auth := registerPortalMemberForTest(t, ctx, first)
	// 改密后旧会话失效，每次用新密码重新登录拿到新的会话。
	change := func(oldPassword, newPassword string) error {
		login, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: auth.Username, Password: oldPassword})
		if err != nil {
			return err
		}
		claims, err := token.ParseMemberAccessToken(ctx, login.AccessToken)
		if err != nil {
			return err
		}
		session := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username, SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
		return NewMemberService().PortalChangePassword(ctx, &model.MemberPortalChangePasswordInput{MemberPortalAuthenticatedInput: session, OldPassword: oldPassword, NewPassword: newPassword})
	}
	if err := change(first, "Member-History-2!"); err != nil {
		t.Fatal(err)
	}
	if err := change("Member-History-2!", "Member-History-3!"); err != nil {
		t.Fatal(err)
	}
	if err := change("Member-History-3!", first); err == nil || !strings.Contains(err.Error(), "最近 4 次") {
		t.Fatalf("a password used 2 changes ago must be rejected, got %v", err)
	}
	if err := change("Member-History-3!", "Member-History-4!"); err != nil {
		t.Fatal(err)
	}
}
