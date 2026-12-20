package configcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// grantConfigCodeTx 给 userID 新加一个只含 code 按钮权限的角色；按钮不存在时在测试事务里临时建一个。
func grantConfigCodeTx(ctx context.Context, tx gdb.TX, tenantID string, userID int64, code string) error {
	menuID, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID, Type: 3, AuthCode: code}).Value("id")
	if err != nil {
		return err
	}
	id := menuID.Int64()
	if id == 0 {
		id = snowflake.GenID()
		if _, err = dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: tenantID, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("ConfigCodeTest%d", id),
			Title: code, Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
			return err
		}
	}
	roleID := snowflake.GenID()
	if _, err = dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: tenantID, Name: "config code", Code: fmt.Sprintf("config-code-%d", roleID), Status: 1}).Insert(); err != nil {
		return err
	}
	if _, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenantID, UserId: userID, RoleId: roleID}).Insert(); err != nil {
		return err
	}
	_, err = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenantID, RoleId: roleID, MenuId: id}).Insert()
	return err
}

// 修复前环境的“需要审批”开关只受环境编辑权限约束：有发布权限的人可以先关掉生产环境的审批、直接发布、再打开，
// 绕过双人审批。关闭审批现在要求审批权限。
func TestTurningOffEnvironmentApprovalRequiresReviewPermissionPostgres(t *testing.T) {
	withConfigSecretScopeFixture(t, func(fx configSecretScopeFixture) error {
		ctx := fx.plain
		appID, err := dao.ConfigNamespace.Ctx(ctx).TX(fx.tx).Where(do.ConfigNamespace{TenantId: fx.tenantID, Id: fx.sourceNamespace}).Value("app_id")
		if err != nil {
			return err
		}
		prodID, err := dao.ConfigEnvironment.Ctx(ctx).TX(fx.tx).Where(do.ConfigEnvironment{TenantId: fx.tenantID, AppId: appID.Int64(), Code: "PROD"}).Value("id")
		if err != nil {
			return err
		}
		if _, err = fx.tx.ExecContext(ctx, "UPDATE config_environment SET require_approval=true WHERE tenant_id=$1 AND id=$2", fx.tenantID, prodID.Int64()); err != nil {
			return err
		}
		disable := model.ConfigCenterEnvironmentUpdateInput{Id: prodID.Int64(), ConfigCenterEnvironmentCreateInput: model.ConfigCenterEnvironmentCreateInput{AppId: appID.Int64(), Code: "PROD", Name: "prod", RequireApproval: false, Status: 1}}
		if _, err = New().EnvironmentUpdate(ctx, disable); err == nil {
			return fmt.Errorf("turning off production approval without the review permission must be rejected")
		}
		keep := disable
		keep.RequireApproval, keep.Name = true, "production"
		if _, err = New().EnvironmentUpdate(ctx, keep); err != nil {
			return fmt.Errorf("editing an environment without turning off approval must stay allowed: %w", err)
		}
		if err = grantConfigCodeTx(ctx, fx.tx, fx.tenantID, userIDFromContext(ctx), "config-center:release:review"); err != nil {
			return err
		}
		if _, err = New().EnvironmentUpdate(ctx, disable); err != nil {
			return fmt.Errorf("a reviewer may turn off approval: %w", err)
		}
		return nil
	})
}
