package user

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 用户列表直接显示角色和岗位名称，不用逐个打开编辑才能看到。
func TestUserListShowsRoleAndPostNamesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		postID := snowflake.GenID()
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postID, TenantId: consts.DefaultTenantId, Name: "列表岗位", Code: fmt.Sprintf("list_post_%d", postID), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User}).Data(do.AdminUser{PostIds: strconv.FormatInt(postID, 10)}).Update(); err != nil {
			return err
		}
		out, err := User().List(ctx, &model.UserListInput{Page: 1, PageSize: 20, Username: f.Username})
		if err != nil {
			return err
		}
		for _, item := range out.Items {
			if item.Id != f.User {
				continue
			}
			if !slices.Contains(item.RoleNames, "删除回归角色") || !slices.Equal(item.PostNames, []string{"列表岗位"}) {
				return fmt.Errorf("the list must name the user's roles and posts, got roles=%v posts=%v", item.RoleNames, item.PostNames)
			}
			return nil
		}
		return fmt.Errorf("fixture user missing from the list: %+v", out.Items)
	})
}
