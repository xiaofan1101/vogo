package recycle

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
	systemaccess "vogo/internal/service/system/access"
	systemmenu "vogo/internal/service/system/menu"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 恢复菜单会连同角色与菜单的关联一起恢复，等同于重新给这些角色添加菜单：与恢复角色一样，操作人必须拥有这个菜单。
// 只有平台租户能管理菜单，夹具在平台租户里构造。
func TestRestoringMenuRoleGrantsRequiresTheOperatorToOwnTheMenuPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		menuID := snowflake.GenID()
		code := fmt.Sprintf("fixture:restore-grant:%d", menuID)
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menuID, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("RestoreGrant%d", menuID), Title: "恢复授权回归", Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: f.Role, MenuId: menuID}).Insert(); err != nil {
			return err
		}
		if err := systemmenu.Menu().Delete(ctx, []int64{menuID}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:menu:deleted:list", "system:menu:deleted:restore"}); err != nil {
			return err
		}
		err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:menu", Ids: []int64{menuID}})
		if err == nil || !strings.Contains(err.Error(), "菜单或按钮权限") {
			return fmt.Errorf("restoring a menu's role grants the operator does not own must be rejected, got %v", err)
		}
		granted, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: f.Role, MenuId: menuID}).Count()
		if err != nil {
			return err
		}
		if granted != 0 {
			return fmt.Errorf("the rejected restore must not grant the menu back to the role")
		}
		// 平台超级管理员不受菜单授予上限约束，照常恢复菜单及其授权。
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: super.Int64()}).Insert(); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:menu", Ids: []int64{menuID}}); err != nil {
			return fmt.Errorf("the platform super administrator must restore the menu, got %v", err)
		}
		if granted, err = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: f.Role, MenuId: menuID}).Count(); err != nil || granted != 1 {
			return fmt.Errorf("the restored menu must be granted back to the role, count=%d err=%v", granted, err)
		}
		return nil
	})
}
