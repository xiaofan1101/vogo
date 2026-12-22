package menu

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 按钮不参与菜单树，挂在按钮下或改成按钮的菜单会从侧边栏消失，所以按钮不能有下级。
func TestButtonsCannotHaveChildMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := snowflake.GenID()
		menuId := func(name string) (int64, error) {
			value, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: name}).Fields("id").Value()
			return value.Int64(), err
		}
		dirName, pageName, buttonName := fmt.Sprintf("HierDir%d", suffix), fmt.Sprintf("HierPage%d", suffix), fmt.Sprintf("HierBtn%d", suffix)
		if err := New().Create(ctx, &model.MenuCreateInput{Name: dirName, Title: "目录", Path: fmt.Sprintf("/hier-%d", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
			return err
		}
		dir, err := menuId(dirName)
		if err != nil {
			return err
		}
		if err := New().Create(ctx, &model.MenuCreateInput{Pid: dir, Name: pageName, Title: "页面", Path: fmt.Sprintf("/hier-%d/page", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
			return err
		}
		page, err := menuId(pageName)
		if err != nil {
			return err
		}
		if err := New().Create(ctx, &model.MenuCreateInput{Pid: page, Name: buttonName, Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("hier:test:%d", suffix), Status: 1}); err != nil {
			return err
		}
		button, err := menuId(buttonName)
		if err != nil {
			return err
		}

		err = New().Create(ctx, &model.MenuCreateInput{Pid: button, Name: pageName + "Child", Title: "挂在按钮下", Path: fmt.Sprintf("/hier-%d/child", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "按钮下") {
			return fmt.Errorf("a menu under a button must be rejected, got %v", err)
		}
		err = New().Update(ctx, &model.MenuUpdateInput{Id: dir, MenuCreateInput: model.MenuCreateInput{Name: dirName, Title: "目录改按钮", Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("hier:dir:%d", suffix), Status: 1}})
		if err == nil || !strings.Contains(err.Error(), "下级") {
			return fmt.Errorf("a menu with children must not become a button, got %v", err)
		}
		return nil
	})
}

// 拖拽排序直接修改 sort 字段，排序字段只读或隐藏时同样拒绝。
func TestMenuSortRespectsTheSortFieldPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := snowflake.GenID()
		dirName := fmt.Sprintf("SortDir%d", suffix)
		if err := New().Create(ctx, &model.MenuCreateInput{Name: dirName, Title: "排序目录", Path: fmt.Sprintf("/sort-%d", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
			return err
		}
		dir, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: dirName}).Fields("id").Value()
		if err != nil {
			return err
		}
		for _, name := range []string{"A", "B"} {
			if err := New().Create(ctx, &model.MenuCreateInput{Pid: dir.Int64(), Name: fmt.Sprintf("SortPage%s%d", name, suffix), Title: "排序页面", Path: fmt.Sprintf("/sort-%d/%s", suffix, name), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
				return err
			}
		}
		children, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Pid: dir.Int64()}).Fields("id").Order("id DESC").Array()
		if err != nil {
			return err
		}
		ids := []int64{children[0].Int64(), children[1].Int64()}
		readonly := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:menu.sort:readonly"}), "system:menu")
		if err := New().Sort(readonly, dir.Int64(), []int64{ids[1], ids[0]}, ids); err == nil {
			return fmt.Errorf("sorting must be rejected when the sort field is read-only")
		}
		if err := New().Sort(ctx, dir.Int64(), []int64{ids[1], ids[0]}, ids); err != nil {
			return fmt.Errorf("sorting with an editable sort field must work, got %v", err)
		}
		return nil
	})
}

// 移动菜单后，持有它的角色要同时有新的上级，否则侧边栏里整棵子树消失，角色也因补上的上级超出授权而保存不了。
// 新上级是目录时自动补上；是页面时要先给角色授权，不能借移动授出页面。
func TestMovedMenusKeepTheirRolesParentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := snowflake.GenID()
		create := func(input model.MenuCreateInput) (int64, error) {
			if err := New().Create(ctx, &input); err != nil {
				return 0, err
			}
			value, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: input.Name}).Fields("id").Value()
			return value.Int64(), err
		}
		from, err := create(model.MenuCreateInput{Name: fmt.Sprintf("MoveFrom%d", suffix), Title: "原目录", Path: fmt.Sprintf("/move-from-%d", suffix), Type: MenuTypeDirectory, Status: 1})
		if err != nil {
			return err
		}
		to, err := create(model.MenuCreateInput{Name: fmt.Sprintf("MoveTo%d", suffix), Title: "新目录", Path: fmt.Sprintf("/move-to-%d", suffix), Type: MenuTypeDirectory, Status: 1})
		if err != nil {
			return err
		}
		host, err := create(model.MenuCreateInput{Name: fmt.Sprintf("MoveHost%d", suffix), Title: "页面", Path: fmt.Sprintf("/move-host-%d", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1})
		if err != nil {
			return err
		}
		pageName := fmt.Sprintf("MovePage%d", suffix)
		page, err := create(model.MenuCreateInput{Pid: from, Name: pageName, Title: "被移动页面", Path: fmt.Sprintf("/move-from-%d/page", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1})
		if err != nil {
			return err
		}
		role, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		for _, menu := range []int64{from, page} {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: bizctx.TenantID(ctx), RoleId: role, MenuId: menu}).Insert(); err != nil {
				return err
			}
		}
		move := model.MenuUpdateInput{Id: page, MenuCreateInput: model.MenuCreateInput{Pid: to, Name: pageName, Title: "被移动页面", Path: fmt.Sprintf("/move-from-%d/page", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}}
		if err := New().Update(ctx, &move); err != nil {
			return err
		}
		granted, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: bizctx.TenantID(ctx), RoleId: role, MenuId: to}).Count()
		if err != nil || granted != 1 {
			return fmt.Errorf("roles holding a moved menu must get its new directory, got %d %v", granted, err)
		}
		move.Pid = host
		if err := New().Update(ctx, &move); err == nil || !strings.Contains(err.Error(), "页面") {
			return fmt.Errorf("moving under a page some roles lack must be rejected, got %v", err)
		}
		return nil
	})
}
