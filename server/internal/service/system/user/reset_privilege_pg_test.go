package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 在哈希阶段给第二个目标授予管理员权限。第二次目标检查必须拒绝整批，包括第一个普通账号。
func TestResetRechecksPrivilegesAfterHashPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:resetPwd")
		if err != nil {
			return err
		}
		id, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
		if err != nil {
			return err
		}
		target := do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}
		original, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Fields("password").Value()
		if err != nil {
			return err
		}
		granted := false
		svc := &UserService{configSvc: Default().configSvc, attachmentSvc: Default().attachmentSvc, tenantRuntimeSvc: Default().tenantRuntimeSvc, hashManagedPassword: func(ctx context.Context, tenant, password string) (string, error) {
			_, e := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenant, RoleId: rid, UserId: id}).Insert()
			granted = e == nil
			return "unused", e
		}}
		err = svc.ResetPassword(ctx, []int64{f.User, id}, "Change-This-673!", "")
		if !granted || gerror.Code(err).Code() != consts.CodeStepUpMfaRequired {
			return fmt.Errorf("expected confirmation after promotion: %v", err)
		}
		after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Fields("password").Value()
		if err != nil {
			return err
		}
		if original.String() != after.String() {
			return fmt.Errorf("mixed batch changed a password before confirmation")
		}
		return nil
	})
}
