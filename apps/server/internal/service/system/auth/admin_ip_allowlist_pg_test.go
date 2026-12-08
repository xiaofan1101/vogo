package auth

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/testutil/bizfixture"
)

// 后台登录 IP 白名单：保存时名单必须包含自己当前的 IP；名单外的 IP 在核对密码之前就被拒绝（不能用来试密码），
// 名单内的 IP 照常登录；清空名单后不再限制。
func TestAdminIPAllowlistGuardsLoginAndSavingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const office, elsewhere, password = "203.0.113.25", "198.51.100.77", "Allowlist-Pass-6621!"
		at := func(ip string) context.Context {
			return bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor, ClientIP: ip})
		}
		hash, err := systemcredential.HashPassword(password)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(do.AdminUser{Password: hash, MustChangePassword: false}).Update(); err != nil {
			return err
		}
		username, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Value("username")
		if err != nil {
			return err
		}
		save := func(ip, list string) error {
			return systemconfig.Config().SaveSettings(at(ip), model.ConfigSaveInput{Values: map[string]string{systemconfig.AdminIPAllowlistKey: list}})
		}
		login := func(ip, password string) error {
			_, err := Auth().Login(at(ip), model.LoginInput{TenantID: consts.DefaultTenantId, Username: username.String(), Password: password})
			return err
		}
		if err := save(elsewhere, "203.0.113.0/24"); err == nil || !strings.Contains(err.Error(), "没有你当前的 IP") {
			return fmt.Errorf("a list without the saver's own IP must be refused, got %v", err)
		}
		if err := save(office, "203.0.113.0/24\n2001:db8::/32"); err != nil {
			return err
		}
		if err := login(elsewhere, "Wrong-Guess-1!"); err == nil || !strings.Contains(err.Error(), "IP 白名单") {
			return fmt.Errorf("an address outside the list must be refused before the password is checked, got %v", err)
		}
		if !AdminIPAllowedTx(ctx, tx, consts.DefaultTenantId, office) || AdminIPAllowedTx(ctx, tx, consts.DefaultTenantId, elsewhere) {
			return fmt.Errorf("requests must follow the saved list")
		}
		if err := login(office, password); err != nil {
			return fmt.Errorf("an address inside the list must sign in, got %v", err)
		}
		if err := save(elsewhere, ""); err != nil {
			return err
		}
		if err := login(elsewhere, password); err != nil {
			return fmt.Errorf("an empty list must not restrict anyone, got %v", err)
		}
		return nil
	})
}
