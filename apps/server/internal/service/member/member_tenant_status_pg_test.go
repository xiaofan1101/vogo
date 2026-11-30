package member

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 修复前会员接口不复查租户状态：平台停用租户后，会员手里的令牌在有效期内照常签到、改资料、改密码；
// 租户已过期或在宽限期时，密码登录和注册也照常成功。现在会员门户只在租户启用且未到期时可用，
// 与 OAuth、短信、扫码入口的规则一致；已登录的请求按会话失效处理。
func TestMemberPortalRequiresAnEnabledUnexpiredTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.19.%d.%d", f.Actor%250, f.Actor/250%250)})
		username, password := fmt.Sprintf("tenant_state_%d", utility.GenID()), "Tenant-State-9274!"
		if err := Member().Edit(ctx, &model.MemberEditInput{Username: username, Password: password, Status: consts.StatusEnabled}); err != nil {
			return err
		}
		login := func() (*model.MemberPortalLoginOutput, error) {
			return Member().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: consts.DefaultTenantId, Username: username, Password: password})
		}
		session, err := login()
		if err != nil {
			return fmt.Errorf("logging in while the tenant is enabled must succeed: %w", err)
		}
		claims, err := utility.ParseMemberAccessToken(ctx, session.AccessToken)
		if err != nil {
			return err
		}
		defer func() {
			_, _ = g.Redis().Del(context.Background(), membersessions.Key(claims.TenantId, claims.MemberId, claims.SessionId))
		}()
		auth := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username, SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
		profile := func() error {
			_, err := Member().PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
			return err
		}
		updateProfile := func() error {
			return Member().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "租户状态"})
		}
		if err := profile(); err != nil {
			return fmt.Errorf("reading the profile while the tenant is enabled must succeed: %w", err)
		}
		register := func() error {
			return Member().PortalRegister(ctx, &model.MemberPortalRegisterInput{TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("tenant_state_new_%d", utility.GenID()), Password: password})
		}

		setTenant := func(status int, expireAt *gtime.Time) error {
			_, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: consts.DefaultTenantId}).
				Data(g.Map{"status": status, "expire_at": expireAt}).Update()
			return err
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
			if err := setTenant(state.status, state.expireAt); err != nil {
				return err
			}
			if err := profile(); err == nil || !strings.Contains(err.Error(), "会员会话已失效") {
				return fmt.Errorf("%s tenant: a logged-in member must not read the profile, got %v", state.name, err)
			}
			if err := updateProfile(); err == nil || !strings.Contains(err.Error(), "会员会话已失效") {
				return fmt.Errorf("%s tenant: a logged-in member must not update the profile, got %v", state.name, err)
			}
			if state.status == consts.TenantStatusDisabled {
				continue // 停用的租户在修复前已由公开配置拒绝登录和注册。
			}
			if _, err := login(); err == nil || !strings.Contains(err.Error(), "会员服务暂不可用") {
				return fmt.Errorf("%s tenant: a password login must be rejected, got %v", state.name, err)
			}
			if err := register(); err == nil || !strings.Contains(err.Error(), "会员服务暂不可用") {
				return fmt.Errorf("%s tenant: a registration must be rejected, got %v", state.name, err)
			}
		}
		if err := setTenant(consts.TenantStatusEnabled, nil); err != nil {
			return err
		}
		if err := profile(); err != nil {
			return fmt.Errorf("the session must work again once the tenant is enabled: %w", err)
		}
		return nil
	})
}
