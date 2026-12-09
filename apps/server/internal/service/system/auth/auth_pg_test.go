package auth

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 后台登录签发的令牌绑定数据库里的会话版本：第一次登录时建立权威版本 1，令牌带 1；版本被递增（改密、踢下线、
// 登出）之后再登录，令牌带当时的权威版本。令牌版本与数据库不一致时鉴权拒绝，所以这里写死或读不到版本，
// 新令牌要么一签发就失效，要么在撤销之后依然有效。
func TestAdminLoginBindsTheTokenToTheDatabaseSessionVersionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const password = "Session-Bind-6621!"
		tenant := consts.DefaultTenantId
		defer systemsession.CleanupAdminSessionCache(context.Background(), tenant, f.Actor)
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).
			Data(do.AdminUser{Password: hash, MustChangePassword: false}).Update(); err != nil {
			return err
		}
		username, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Value("username")
		if err != nil {
			return err
		}
		loginCtx := bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("203.0.113.%d", snowflake.GenID()%250)})
		// loginAndCompare 登录一次，核对返回、令牌和数据库三处的会话版本都是 want。
		loginAndCompare := func(want int64, when string) error {
			out, err := Auth().Login(loginCtx, model.LoginInput{TenantID: tenant, Username: username.String(), Password: password})
			if err != nil {
				return fmt.Errorf("%s: login: %w", when, err)
			}
			claims, err := token.ParseAccessToken(ctx, out.AccessToken)
			if err != nil {
				return err
			}
			stored, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.Actor)
			if err != nil {
				t.Errorf("%s: the login must leave a session version in the database: %v", when, err)
			}
			if out.SessionVersion != want || claims.SessionVersion != want || stored != want {
				t.Errorf("%s: session version returned=%d token=%d database=%d, want %d", when, out.SessionVersion, claims.SessionVersion, stored, want)
			}
			return nil
		}

		if err := loginAndCompare(1, "first login"); err != nil {
			return err
		}
		for range 2 {
			if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, f.Actor); err != nil {
				return err
			}
		}
		return loginAndCompare(3, "login after two revocations")
	})
}
