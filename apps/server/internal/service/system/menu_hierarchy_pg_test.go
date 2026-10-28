package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 按钮不参与菜单树，挂在按钮下或改成按钮的菜单会从侧边栏消失，所以按钮不能有下级。
func TestButtonsCannotHaveChildMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := utility.GenID()
		menuId := func(name string) (int64, error) {
			value, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: name}).Fields("id").Value()
			return value.Int64(), err
		}
		dirName, pageName, buttonName := fmt.Sprintf("HierDir%d", suffix), fmt.Sprintf("HierPage%d", suffix), fmt.Sprintf("HierBtn%d", suffix)
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: dirName, Title: "目录", Path: fmt.Sprintf("/hier-%d", suffix), Type: menuTypeDirectory, Status: 1}); err != nil {
			return err
		}
		dir, err := menuId(dirName)
		if err != nil {
			return err
		}
		if err := Menu().Edit(ctx, &model.MenuEditInput{Pid: dir, Name: pageName, Title: "页面", Path: fmt.Sprintf("/hier-%d/page", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
			return err
		}
		page, err := menuId(pageName)
		if err != nil {
			return err
		}
		if err := Menu().Edit(ctx, &model.MenuEditInput{Pid: page, Name: buttonName, Title: "按钮", Type: menuTypeButton, AuthCode: fmt.Sprintf("hier:test:%d", suffix), Status: 1}); err != nil {
			return err
		}
		button, err := menuId(buttonName)
		if err != nil {
			return err
		}

		err = Menu().Edit(ctx, &model.MenuEditInput{Pid: button, Name: pageName + "Child", Title: "挂在按钮下", Path: fmt.Sprintf("/hier-%d/child", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "按钮下") {
			return fmt.Errorf("a menu under a button must be rejected, got %v", err)
		}
		err = Menu().Edit(ctx, &model.MenuEditInput{Id: dir, Name: dirName, Title: "目录改按钮", Type: menuTypeButton, AuthCode: fmt.Sprintf("hier:dir:%d", suffix), Status: 1})
		if err == nil || !strings.Contains(err.Error(), "下级") {
			return fmt.Errorf("a menu with children must not become a button, got %v", err)
		}
		return nil
	})
}

// 拖拽排序直接修改 sort 字段，排序字段只读或隐藏时同样拒绝。
func TestMenuSortRespectsTheSortFieldPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := utility.GenID()
		dirName := fmt.Sprintf("SortDir%d", suffix)
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: dirName, Title: "排序目录", Path: fmt.Sprintf("/sort-%d", suffix), Type: menuTypeDirectory, Status: 1}); err != nil {
			return err
		}
		dir, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: dirName}).Fields("id").Value()
		if err != nil {
			return err
		}
		for _, name := range []string{"A", "B"} {
			if err := Menu().Edit(ctx, &model.MenuEditInput{Pid: dir.Int64(), Name: fmt.Sprintf("SortPage%s%d", name, suffix), Title: "排序页面", Path: fmt.Sprintf("/sort-%d/%s", suffix, name), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
				return err
			}
		}
		children, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Pid: dir.Int64()}).Fields("id").Order("id DESC").Array()
		if err != nil {
			return err
		}
		ids := []int64{children[0].Int64(), children[1].Int64()}
		readonly := fieldpolicy.With(ctx, fieldpolicy.New([]string{"system:menu.sort:readonly"}), "system:menu")
		if err := Menu().Sort(readonly, dir.Int64(), ids); err == nil {
			return fmt.Errorf("sorting must be rejected when the sort field is read-only")
		}
		if err := Menu().Sort(ctx, dir.Int64(), ids); err != nil {
			return fmt.Errorf("sorting with an editable sort field must work, got %v", err)
		}
		return nil
	})
}
