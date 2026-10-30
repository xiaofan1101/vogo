package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func setRoleFieldPermissions(ctx context.Context, tx gdb.TX, roleId int64, codes ...string) error {
	_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New(codes)}).Update()
	return err
}

func editRoleFields(ctx context.Context, tx gdb.TX, roleId int64, codes []string) error {
	role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId, TenantId: consts.DefaultTenantId}).Fields("name,code,data_scope").One()
	if err != nil {
		return err
	}
	return Role().Edit(ctx, &model.RoleEditInput{Id: roleId, Name: role["name"].String(), Code: role["code"].String(), DataScope: role["data_scope"].Int(), Status: 1, FieldPermissions: codes})
}

// 字段权限和菜单、数据范围一样有授予上限：非内置管理员放宽角色的字段、授予字段更宽的角色时都不能超出自己的字段权限。
func TestFieldGrantsCannotExceedTheOperatorsFieldModesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:role:edit", "system:user:edit"}); err != nil {
			return err
		}
		actorRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if err := setRoleFieldPermissions(ctx, tx, actorRole.Int64(), "system:user.realName:hidden"); err != nil {
			return err
		}
		role, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.phone:editable"}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("granting a field mode wider than the operator's must be rejected, got %v", err)
		}
		if err := setRoleFieldPermissions(ctx, tx, role, "system:user.realName:hidden"); err != nil {
			return err
		}
		if err := editRoleFields(ctx, tx, role, []string{}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("removing a hidden rule beyond the operator's own mode must be rejected, got %v", err)
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.realName:hidden", "system:user.phone:hidden"}); err != nil {
			return fmt.Errorf("keeping or tightening field modes must be allowed, got %v", err)
		}

		wide, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		if err := setRoleFieldPermissions(ctx, tx, wide, "system:user.phone:readonly"); err != nil {
			return err
		}
		if err := Role().AddMembers(ctx, wide, []int64{f.User}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("granting a role with wider fields must be rejected, got %v", err)
		}

		// 内置管理员是租户字段配置的最终权限人，按租户可授权目录授予。
		adminRole, err := builtinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: adminRole}).Insert(); err != nil {
			return err
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.phone:editable"}); err != nil {
			return fmt.Errorf("a builtin administrator must configure fields within the tenant catalog, got %v", err)
		}
		return nil
	})
}
