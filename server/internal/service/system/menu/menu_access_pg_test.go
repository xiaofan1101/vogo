package menu

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 权限标识两端的空格要去掉，否则按钮的权限永远对不上。
func TestMenuAuthCodeIsSavedTrimmedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("test:trim:%d", snowflake.GenID())
		if err := New().Create(ctx, &model.MenuCreateInput{Name: fmt.Sprintf("Trim%d", snowflake.GenID()), Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: "  " + code + "  ", Status: 1}); err != nil {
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
		suffix := snowflake.GenID()
		pageName, code := fmt.Sprintf("GatedPage%d", suffix), fmt.Sprintf("test:gated:%d", suffix)
		if err := New().Create(ctx, &model.MenuCreateInput{Name: pageName, Title: "页面", Path: fmt.Sprintf("/gated-%d", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
			return err
		}
		page, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: pageName}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := New().Create(ctx, &model.MenuCreateInput{Pid: page.Int64(), Name: pageName + "Btn", Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: 1}); err != nil {
			return err
		}
		button, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: pageName + "Btn"}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list"}); err != nil {
			return err
		}
		role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenant, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		for _, menu := range []int64{page.Int64(), button.Int64()} {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenant, RoleId: role.Int64(), MenuId: menu}).Insert(); err != nil {
				return err
			}
		}
		if allowed, err := systemaccess.HasAnyAccessCode(ctx, f.Actor, []string{code}); err != nil || !allowed {
			return fmt.Errorf("an enabled page must grant its button, got %v %v", allowed, err)
		}
		if err := New().SetStatus(ctx, []int64{page.Int64()}, consts.StatusDisabled); err != nil {
			return err
		}
		if allowed, err := systemaccess.HasAnyAccessCode(ctx, f.Actor, []string{code}); err != nil || allowed {
			return fmt.Errorf("a disabled page must no longer grant its button, got %v %v", allowed, err)
		}
		codes, err := systemaccess.GetAccessCodes(ctx, f.Actor)
		if err != nil || slices.Contains(codes, code) {
			return fmt.Errorf("the button under a disabled page must not be listed, got %v %v", codes, err)
		}
		return nil
	})
}

// 修改按钮的权限标识等同于把新权限授给持有这个按钮的角色，新标识必须是操作人自己有的权限。
func TestMenuAuthCodeChangesCannotExceedTheOperatorsPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		own := fmt.Sprintf("test:own:%d", snowflake.GenID())
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:menu:edit", own}); err != nil {
			return err
		}
		button, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Type: systemaccess.MenuTypeButton, AuthCode: own}).Fields("id,name").One()
		if err != nil {
			return err
		}
		input := model.MenuUpdateInput{Id: button["id"].Int64(), MenuCreateInput: model.MenuCreateInput{Name: button["name"].String(), Title: "改名按钮", Type: systemaccess.MenuTypeButton, AuthCode: own, Status: 1}}
		if err := New().Update(ctx, &input); err != nil {
			return fmt.Errorf("editing a button without changing its code must be allowed, got %v", err)
		}
		// 权限标识唯一，先把别人的按钮改走再占用它的标识是同一条路径，两步都要拦。
		input.AuthCode = fmt.Sprintf("test:unheld:%d", snowflake.GenID())
		if err := New().Update(ctx, &input); err == nil || !strings.Contains(err.Error(), "自己没有的权限") {
			return fmt.Errorf("changing a button to a code the operator lacks must be rejected, got %v", err)
		}
		other, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Type: systemaccess.MenuTypeButton, AuthCode: "system:role:delete"}).Fields("id,name,pid").One()
		if err != nil {
			return err
		}
		err = New().Update(ctx, &model.MenuUpdateInput{Id: other["id"].Int64(), MenuCreateInput: model.MenuCreateInput{Pid: other["pid"].Int64(), Name: other["name"].String(), Title: "改走按钮", Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("test:moved:%d", snowflake.GenID()), Status: 1}})
		if err == nil || !strings.Contains(err.Error(), "自己没有的权限") {
			return fmt.Errorf("renaming another button's code must be rejected, got %v", err)
		}
		return nil
	})
}
