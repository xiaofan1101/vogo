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
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 用户列表直接显示角色和岗位名称，不用逐个打开编辑才能看到。
func TestUserListShowsRoleAndPostNamesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		postID := snowflake.GenID()
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postID, TenantId: consts.DefaultTenantId, Name: "列表岗位", Code: fmt.Sprintf("list_post_%d", postID), Status: 1}).Insert(); err != nil {
			return err
		}
		edit := model.UserUpdateInput{Id: f.User, UserCreateInput: model.UserCreateInput{
			Username: f.Username, RealName: "岗位成员", Status: consts.StatusEnabled, PostIds: strconv.FormatInt(postID, 10),
		}}
		if err := Default().Update(ctx, &edit); err != nil {
			return err
		}
		// 岗位已不可用时拒绝整次修改，保留已生效的岗位和姓名。
		edit.PostIds = strconv.FormatInt(snowflake.GenID(), 10)
		edit.RealName = "不应生效"
		err := Default().Update(ctx, &edit)
		if msg, ok := inputerror.Message(err); !ok || msg.Key != "post.not_found_or_deleted" {
			return fmt.Errorf("unexpected result when assigning a missing post: %v", err)
		}
		out, err := Default().List(ctx, &model.UserListInput{Page: 1, PageSize: 20, Username: f.Username})
		if err != nil {
			return err
		}
		for _, item := range out.Items {
			if item.Id != f.User {
				continue
			}
			if item.RealName != "岗位成员" || !slices.Contains(item.RoleNames, "删除回归角色") || !slices.Equal(item.PostNames, []string{"列表岗位"}) {
				return fmt.Errorf("the list must retain the user's name, roles and posts after a rejected edit")
			}
			return nil
		}
		return fmt.Errorf("fixture user missing from the list: %+v", out.Items)
	})
}

// 部门只影响名称展示和部门筛选。部门被删除后，仍要列出所属用户，但不能按已删除的名称搜到他。
func TestUserListDepartmentVisibilityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		deptID := snowflake.GenID()
		dept := do.AdminDept{Id: deptID, TenantId: consts.DefaultTenantId}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{
			Id: deptID, TenantId: consts.DefaultTenantId, Name: "列表部门", CreatedBy: f.Actor,
		}).Insert(); err != nil {
			return err
		}
		user := do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(user).Data(do.AdminUser{DeptId: deptID}).Update(); err != nil {
			return err
		}
		const byName = `{"deptName":"列表部门"}`
		check := func(filters string, want int, name string) error {
			list, err := Default().List(ctx, &model.UserListInput{Page: 1, PageSize: 1, DeptId: deptID, Filters: filters})
			if err != nil {
				return err
			}
			if list.Total != want || len(list.Items) != want {
				return fmt.Errorf("department filter %q: total %d, items %d, want %d", filters, list.Total, len(list.Items), want)
			}
			if want == 1 && (list.Items[0].Id != f.User || list.Items[0].DeptName != name) {
				return fmt.Errorf("department filter %q: expected the fixture user with department %q", filters, name)
			}
			return nil
		}
		if err := check(byName, 1, "列表部门"); err != nil {
			return err
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(dept).Delete(); err != nil {
			return err
		}
		if err := check(byName, 0, ""); err != nil {
			return err
		}
		if err := check("", 1, ""); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(user).Delete(); err != nil {
			return err
		}
		return check("", 0, "")
	})
}
