package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 新账号的三个开关都是开的，数据库列默认值与代码认的三个键一致；本人改过之后读到改后的值。
func TestNotificationPreferencesDefaultOnAndSavedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{UserID: f.User})
		stored, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Value("notification_preferences")
		if err != nil {
			return err
		}
		keys := stored.Map()
		if len(keys) != 3 || keys["accountSecurity"] != true || keys["systemMessage"] != true || keys["todoTask"] != true {
			return fmt.Errorf("the column default is %s, want the three switches on", stored.String())
		}
		if got, err := Default().GetNotificationPreferences(ctx); err != nil || got != (model.NotificationPreferences{AccountSecurity: true, SystemMessage: true, TodoTask: true}) {
			return fmt.Errorf("a new account reads %+v %v, want everything on", got, err)
		}
		want := model.NotificationPreferences{AccountSecurity: true}
		if err := Default().UpdateNotificationPreferences(ctx, want); err != nil {
			return err
		}
		if got, err := Default().GetNotificationPreferences(ctx); err != nil || got != want {
			return fmt.Errorf("after saving reads %+v %v, want %+v", got, err, want)
		}
		return nil
	})
}
