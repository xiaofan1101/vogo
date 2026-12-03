package member

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// registerPortalMemberForTest 在默认租户注册一个会员并登录，返回门户已登录的身份。测试结束删除该会员。
func registerPortalMemberForTest(t *testing.T, ctx context.Context, password string) model.MemberPortalAuthenticatedInput {
	t.Helper()
	username := fmt.Sprintf("pwd_rate_%d", utility.GenID())
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.tenant_member_login_log WHERE tenant_id='default' AND username=$1", username)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.tenant_member WHERE tenant_id='default' AND username=$1", username)
	})
	if err := Member().PortalRegister(ctx, agreedPortalRegisterInput(t, ctx, model.MemberPortalRegisterInput{TenantId: consts.DefaultTenantId, Username: username, Password: password})); err != nil {
		t.Fatal(err)
	}
	login, err := Member().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: username, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := utility.ParseMemberAccessToken(ctx, login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	return model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
		SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
}

// 修复前门户改密核对原密码不限次数：拿到会员令牌的人可以一直猜原密码，猜中就改密，永久夺走账号。
func TestPortalChangePasswordLimitsOldPasswordGuessesPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", utility.GenID()%250)})
	const password = "Portal-Rate-9274!"
	auth := registerPortalMemberForTest(t, ctx, password)
	guess := &model.MemberPortalChangePasswordInput{MemberPortalAuthenticatedInput: auth, OldPassword: "wrong-guess", NewPassword: "Portal-New-8163!"}
	for attempt := 1; attempt <= portalChangePasswordLimit; attempt++ {
		if err := Member().PortalChangePassword(ctx, guess); err == nil || !strings.Contains(err.Error(), "原密码错误") {
			t.Fatalf("attempt %d must fail as a wrong old password, got %v", attempt, err)
		}
	}
	guess.OldPassword = password
	if err := Member().PortalChangePassword(ctx, guess); err == nil || !strings.Contains(err.Error(), "auth_rate_limited") {
		t.Fatalf("guesses beyond the limit must be throttled even with the right password, got %v", err)
	}
}

// 修复前会员资料里的邮箱有唯一索引：改资料时填别人的邮箱返回 500、否则返回 200，任一会员都能逐个确认某邮箱是不是本租户会员。
// 邮箱只是联系方式、不是登录凭据，现在不再要求唯一。（联系手机号已不能在门户修改，只能由后台录入。）
func TestPortalProfileUpdateDoesNotRevealOtherMembersEmailPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL and Redis integration services")
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", utility.GenID()%250)})
	owner := registerPortalMemberForTest(t, ctx, "Portal-Owner-5182!")
	email := fmt.Sprintf("owner-%d@example.com", utility.GenID())
	if _, err := g.DB().Exec(ctx, "UPDATE shared.tenant_member SET email=$1 WHERE tenant_id='default' AND id=$2", email, owner.MemberId); err != nil {
		t.Fatal(err)
	}
	prober := registerPortalMemberForTest(t, ctx, "Portal-Probe-5182!")
	if err := Member().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: prober, Email: email, Nickname: "probe"}); err != nil {
		t.Fatalf("saving an email another member also uses must not fail and reveal that member: %v", err)
	}
}
