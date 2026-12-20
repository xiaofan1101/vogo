package member

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/token"
	"vogo/internal/model"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 修复前会员接口不复查租户状态：平台停用租户后，会员手里的令牌在有效期内照常签到、改资料、改密码；
// 租户已过期或在宽限期时，密码登录和注册也照常成功。现在会员门户只在租户启用且未到期时可用，
// 与 OAuth、短信、扫码入口的规则一致；已登录的请求按会话失效处理。
func TestMemberPortalRequiresAnEnabledUnexpiredTenantPostgres(t *testing.T) {
	// 平台租户始终启用（数据库约束 chk_tenant_platform），状态切换用一个独立租户。
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM shared.tenant_member_login_log WHERE tenant_id=$1", "DELETE FROM shared.tenant_member WHERE tenant_id=$1"} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: snowflake.GenID(), ClientIP: fmt.Sprintf("198.19.%d.%d", snowflake.GenID()%250, snowflake.GenID()/7%250)})
	username, password := fmt.Sprintf("tenant_state_%d", snowflake.GenID()), "Tenant-State-9274!"
	if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
		t.Fatal(err)
	}
	login := func() (*model.MemberPortalLoginOutput, error) {
		return NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenantID, Username: username, Password: password})
	}
	session, err := login()
	if err != nil {
		t.Fatalf("logging in while the tenant is enabled must succeed: %v", err)
	}
	claims, err := token.ParseMemberAccessToken(ctx, session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.Redis().Del(context.Background(), membersessions.Key(claims.TenantId, claims.MemberId, claims.SessionId))
	})
	auth := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username, SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
	profile := func() error {
		_, err := NewMemberService().PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
		return err
	}
	updateProfile := func() error {
		return NewMemberService().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "租户状态"})
	}
	if err := profile(); err != nil {
		t.Fatalf("reading the profile while the tenant is enabled must succeed: %v", err)
	}
	register := func() error {
		return NewMemberService().PortalRegister(ctx, &model.MemberPortalRegisterInput{TenantId: tenantID, Username: fmt.Sprintf("tenant_state_new_%d", snowflake.GenID()), Password: password})
	}
	setTenant := func(status int, expireAt *gtime.Time) {
		if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET status=$2, expire_at=$3 WHERE id=$1", tenantID, status, expireAt); err != nil {
			t.Fatal(err)
		}
	}
	past := gtime.Now().Add(-time.Hour)
	for _, state := range []struct {
		name     string
		status   int
		expireAt *gtime.Time
	}{
		{name: "disabled", status: consts.TenantStatusDisabled},
		{name: "expired", status: consts.TenantStatusExpired, expireAt: past},
		{name: "grace", status: consts.TenantStatusGrace, expireAt: past},
		{name: "enabled past its expiry", status: consts.TenantStatusEnabled, expireAt: past},
	} {
		setTenant(state.status, state.expireAt)
		if err := profile(); err == nil || !strings.Contains(err.Error(), "会员会话已失效") {
			t.Fatalf("%s tenant: a logged-in member must not read the profile, got %v", state.name, err)
		}
		if err := updateProfile(); err == nil || !strings.Contains(err.Error(), "会员会话已失效") {
			t.Fatalf("%s tenant: a logged-in member must not update the profile, got %v", state.name, err)
		}
		if state.status == consts.TenantStatusDisabled {
			continue // 停用的租户在修复前已由公开配置拒绝登录和注册。
		}
		if _, err := login(); err == nil || !strings.Contains(err.Error(), "会员服务暂不可用") {
			t.Fatalf("%s tenant: a password login must be rejected, got %v", state.name, err)
		}
		if err := register(); err == nil || !strings.Contains(err.Error(), "会员服务暂不可用") {
			t.Fatalf("%s tenant: a registration must be rejected, got %v", state.name, err)
		}
	}
	setTenant(consts.TenantStatusEnabled, nil)
	if err := profile(); err != nil {
		t.Fatalf("the session must work again once the tenant is enabled: %v", err)
	}
}
