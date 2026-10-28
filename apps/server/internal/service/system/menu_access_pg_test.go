package system

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 权限标识两端的空格要去掉，否则按钮的权限永远对不上。
func TestMenuAuthCodeIsSavedTrimmedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("test:trim:%d", utility.GenID())
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: fmt.Sprintf("Trim%d", utility.GenID()), Title: "按钮", Type: menuTypeButton, AuthCode: "  " + code + "  ", Status: 1}); err != nil {
			return err
		}
		count, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, AuthCode: code}).Count()
		if err != nil || count != 1 {
			return fmt.Errorf("the permission code must be stored without surrounding spaces, got %d %v", count, err)
		}
		return nil
	})
}

// 停用页面菜单后，页面下按钮对应的接口权限也随之失效，不能绕过页面直接调用接口。
func TestDisablingAPageRevokesItsButtonsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		suffix := utility.GenID()
		pageName, code := fmt.Sprintf("GatedPage%d", suffix), fmt.Sprintf("test:gated:%d", suffix)
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: pageName, Title: "页面", Path: fmt.Sprintf("/gated-%d", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
			return err
		}
		page, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: pageName}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := Menu().Edit(ctx, &model.MenuEditInput{Pid: page.Int64(), Name: pageName + "Btn", Title: "按钮", Type: menuTypeButton, AuthCode: code, Status: 1}); err != nil {
			return err
		}
		button, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: pageName + "Btn"}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:user:list"}); err != nil {
			return err
		}
		role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenant, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		for _, menu := range []int64{page.Int64(), button.Int64()} {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: tenant, RoleId: role.Int64(), MenuId: menu}).Insert(); err != nil {
				return err
			}
		}
		if allowed, err := Menu().HasAnyAccessCode(ctx, f.Actor, []string{code}); err != nil || !allowed {
			return fmt.Errorf("an enabled page must grant its button, got %v %v", allowed, err)
		}
		if err := Menu().SetStatus(ctx, []int64{page.Int64()}, consts.StatusDisabled); err != nil {
			return err
		}
		if allowed, err := Menu().HasAnyAccessCode(ctx, f.Actor, []string{code}); err != nil || allowed {
			return fmt.Errorf("a disabled page must no longer grant its button, got %v %v", allowed, err)
		}
		codes, err := Menu().GetAccessCodes(ctx, f.Actor)
		if err != nil || slices.Contains(codes, code) {
			return fmt.Errorf("the button under a disabled page must not be listed, got %v %v", codes, err)
		}
		return nil
	})
}
