package user

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 密码有效天数（默认 0 不过期）：本地密码设置满这么多天后，登录照常签发令牌，但要先修改密码（与首次改密相同的限制）；
// 设为 0 时不过期；企业身份源账号没有本地密码，不受影响。
func TestAdminPasswordExpiresAfterTheConfiguredDaysPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
		const password = "Expiry-Pass-8812!"
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		username, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Value("username")
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).
			Data(do.AdminUser{Password: hash, MustChangePassword: false, PasswordChangedAt: gtime.New(time.Now().Add(-100 * 24 * time.Hour))}).Update(); err != nil {
			return err
		}
		setMaxAge := func(days string) error {
			return systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: consts.DefaultTenantId, Key: systemconfig.PasswordMaxAgeDaysKey, Value: days, Name: "密码有效天数", Group: "security", Type: "number"})
		}
		login := func() (*model.LoginOutput, error) {
			return systemauth.Auth().Login(ctx, model.LoginInput{TenantID: consts.DefaultTenantId, Username: username.String(), Password: password})
		}
		if err := setMaxAge("0"); err != nil {
			return err
		}
		res, err := login()
		if err != nil {
			return err
		}
		if res.MustChangePassword || res.PasswordExpired {
			return fmt.Errorf("0 days must never expire a password, got must=%v expired=%v", res.MustChangePassword, res.PasswordExpired)
		}
		if err := setMaxAge("90"); err != nil {
			return err
		}
		res, err = login()
		if err != nil {
			return err
		}
		if !res.MustChangePassword || !res.PasswordExpired || res.AccessToken == "" {
			return fmt.Errorf("a password set 100 days ago must expire after 90 days, got must=%v expired=%v", res.MustChangePassword, res.PasswordExpired)
		}
		info, err := User().GetUserInfo(ctx, f.Actor)
		if err != nil {
			return err
		}
		if !info.MustChangePassword || !info.PasswordExpired {
			return fmt.Errorf("user info must report the expired password, got must=%v expired=%v", info.MustChangePassword, info.PasswordExpired)
		}
		return nil
	})
}
