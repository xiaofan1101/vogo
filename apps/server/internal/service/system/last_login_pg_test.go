package system

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 登录成功记录最近登录时间，供用户列表展示；不改动账号的修改时间。
func TestSuccessfulLoginRecordsLastLoginTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("login_time_%d", utility.GenID())
		password := "LoginTime-9274!"
		if err := User().Edit(ctx, &model.UserEditInput{Username: name, Password: password, RealName: "登录时间", Status: 1, RoleIds: []int64{f.Role}}); err != nil {
			return err
		}
		var before struct {
			Id        int64     `json:"id"`
			UpdatedAt time.Time `json:"updated_at"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id,updated_at").Scan(&before); err != nil {
			return err
		}
		if _, err := Auth().Login(ctx, model.LoginInput{Username: name, Password: password, TenantID: consts.DefaultTenantId}); err != nil {
			return err
		}
		out, err := User().List(ctx, &model.UserListInput{Page: 1, PageSize: 20, Username: name})
		if err != nil {
			return err
		}
		if len(out.Items) != 1 || out.Items[0].LastLoginAt == nil || time.Since(out.Items[0].LastLoginAt.Time) > time.Minute {
			return fmt.Errorf("a successful login must be shown as the last login, got %+v", out.Items)
		}
		updatedAt, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: before.Id}).Fields("updated_at").Value()
		if err != nil || !updatedAt.Time().Equal(before.UpdatedAt) {
			return fmt.Errorf("signing in must not count as modifying the account, %v -> %v (%v)", before.UpdatedAt, updatedAt, err)
		}
		return nil
	})
}
