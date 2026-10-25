package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
)

// 管理员不能删除或停用自己正在使用的账号，否则可能没有人能再登录管理。
func TestAdministratorCannotDeleteOrDisableTheirOwnAccountPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		for name, attempt := range map[string]func() error{
			"delete":  func() error { return User().Delete(ctx, []int64{f.Actor, f.User}) },
			"disable": func() error { return User().SetStatus(ctx, []int64{f.User, f.Actor}, consts.StatusDisabled) },
			"edit": func() error {
				var actor struct {
					Username string `json:"username"`
					RealName string `json:"real_name"`
				}
				if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name").Scan(&actor); err != nil {
					return err
				}
				return User().Edit(ctx, &model.UserEditInput{Id: f.Actor, Username: actor.Username, RealName: actor.RealName, Status: consts.StatusDisabled})
			},
		} {
			if err := attempt(); err == nil || !strings.Contains(err.Error(), "当前登录账号") {
				return fmt.Errorf("%s of the signed-in account must be rejected, got %v", name, err)
			}
		}
		status, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Fields("status").Value()
		if err != nil || status.Int() != consts.StatusEnabled {
			return fmt.Errorf("a rejected batch must not change other accounts, got %v %v", status, err)
		}
		return nil
	})
}
