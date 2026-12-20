package user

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
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 后台修改密码按历史密码检查个数（这里设为 4，含当前密码）拒绝最近用过的密码；每次改密记下设置时间，历史只留 3 个旧密码。
func TestAdminChangePasswordRejectsRecentlyUsedPasswordsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.51.100.%d", snowflake.GenID()%250)})
		if err := systemconfig.New().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: consts.DefaultTenantId, Key: systemconfig.PasswordHistoryCountKey, Value: "4", Name: "历史密码检查个数", Group: "security", Type: "number"}); err != nil {
			return err
		}
		first := "History-Pass-1!"
		hash, err := systemcredential.HashPassword(first)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(do.AdminUser{Password: hash}).Update(); err != nil {
			return err
		}
		if err := Default().ChangePassword(ctx, first, "History-Pass-2!"); err != nil {
			return err
		}
		if err := Default().ChangePassword(ctx, "History-Pass-2!", "History-Pass-3!"); err != nil {
			return err
		}
		if err := Default().ChangePassword(ctx, "History-Pass-3!", first); err == nil || !strings.Contains(err.Error(), "最近 4 次") {
			return fmt.Errorf("a password used 3 changes ago must be rejected, got %v", err)
		}
		if err := Default().ChangePassword(ctx, "History-Pass-3!", "History-Pass-4!"); err != nil {
			return err
		}
		var user entity.AdminUser
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("password_changed_at, password_history").Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Scan(&user); err != nil {
			return err
		}
		if user.PasswordChangedAt == nil || len(systemcredential.PasswordHistoryHashes(user.PasswordHistory)) != 3 {
			return fmt.Errorf("the change time and 3 old passwords must be kept, got %v %d", user.PasswordChangedAt, len(systemcredential.PasswordHistoryHashes(user.PasswordHistory)))
		}
		return nil
	})
}
