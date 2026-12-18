package auth_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 锁屏解锁由服务端核对当前账号的登录密码：浏览器不保存锁屏密码，密码正确才放行；企业身份源账号没有本地密码，
// 只能回登录页重新登录；核对次数与修改密码共用一份限流，持有会话的人不能借锁屏接口爆破密码。
func TestUnlockScreenVerifiesCurrentLoginPasswordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", snowflake.GenID()%250)})
		const password = "Unlock-Pass-8841!"
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		setActor := func(data do.AdminUser) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(data).Update()
			return err
		}
		if err := setActor(do.AdminUser{Password: hash}); err != nil {
			return err
		}

		if err := systemauth.Auth().UnlockScreen(ctx, password); err != nil {
			return fmt.Errorf("the current login password must unlock the screen, got %v", err)
		}
		if err := systemauth.Auth().UnlockScreen(ctx, "Wrong-Guess-1!"); err == nil || !strings.Contains(err.Error(), "登录密码不正确") {
			return fmt.Errorf("a wrong password must not unlock the screen, got %v", err)
		}
		if err := setActor(do.AdminUser{IdentitySourceId: 7, LocalLoginEnabled: false}); err != nil {
			return err
		}
		if err := systemauth.Auth().UnlockScreen(ctx, password); err == nil || !strings.Contains(err.Error(), "重新登录") {
			return fmt.Errorf("an enterprise account without a local password must sign in again, got %v", err)
		}
		if err := setActor(do.AdminUser{IdentitySourceId: 0, LocalLoginEnabled: true}); err != nil {
			return err
		}
		// 只有输错的密码占次数：上面成功解锁和企业账号被拒的那两次不算，前面已经错了 1 次。
		for attempt := 2; attempt <= systemcredential.CurrentPasswordAccountLimit; attempt++ {
			if err := systemauth.Auth().UnlockScreen(ctx, fmt.Sprintf("Wrong-Guess-%d!", attempt)); err == nil || !strings.Contains(err.Error(), "登录密码不正确") {
				return fmt.Errorf("attempt %d must fail as a wrong password, got %v", attempt, err)
			}
		}
		if err := systemuser.User().ChangePassword(ctx, password, "Changed-Pass-9274!"); err == nil || !strings.Contains(err.Error(), "频繁") {
			return fmt.Errorf("unlock guesses and password changes must share one limit, got %v", err)
		}
		if err := systemauth.Auth().UnlockScreen(ctx, password); err == nil || !strings.Contains(err.Error(), "频繁") {
			return fmt.Errorf("unlocking beyond the limit must be throttled, got %v", err)
		}
		return nil
	})
}

// 账号安全操作的复核：本地密码账号必须输入当前登录密码；企业身份源账号没有本地密码，复核交给身份源登录。
func TestVerifyOperatorSkipsAccountsWithoutLocalPasswordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", snowflake.GenID()%250)})
		const password = "Operator-Pass-5127!"
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		setActor := func(data do.AdminUser) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(data).Update()
			return err
		}
		if err := setActor(do.AdminUser{Password: hash}); err != nil {
			return err
		}
		if err := systemauth.Auth().VerifyOperator(ctx, ""); err == nil || !strings.Contains(err.Error(), "请输入登录密码") {
			return fmt.Errorf("a local account must enter its password, got %v", err)
		}
		if err := systemauth.Auth().VerifyOperator(ctx, "Wrong-Guess-1!"); err == nil || !strings.Contains(err.Error(), "登录密码不正确") {
			return fmt.Errorf("a wrong password must be rejected, got %v", err)
		}
		if err := systemauth.Auth().VerifyOperator(ctx, password); err != nil {
			return fmt.Errorf("the current password must pass, got %v", err)
		}
		if err := setActor(do.AdminUser{IdentitySourceId: 7, LocalLoginEnabled: false}); err != nil {
			return err
		}
		if err := systemauth.Auth().VerifyOperator(ctx, ""); err != nil {
			return fmt.Errorf("an enterprise account without a local password must not be asked for one, got %v", err)
		}
		return nil
	})
}
