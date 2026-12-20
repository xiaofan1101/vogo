package tenant

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 新租户的内置管理员角色默认能看到并修改员工邮箱、手机号（字段目录里默认隐藏的字段），没有任何隐藏字段，
// 开箱就能导出全部数据；不依赖套餐里有没有角色管理菜单。目录新增默认隐藏的字段时这里会失败，提醒决定管理员的默认权限。
func TestNewTenantAdminRoleHasNoHiddenFieldsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID, users, err := resetTargetTenant(ctx, tx, false)
		if err != nil {
			return err
		}
		return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			if err := Default().initTenantAccess(ctx, tx, tenantID, nil, nil, users[0], f.Actor); err != nil {
				return err
			}
			var role struct {
				FieldPermissions []string `json:"field_permissions"`
			}
			if err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantID, Code: consts.RoleCodeTenantAdmin}).
				Fields("field_permissions").Scan(&role); err != nil {
				return err
			}
			policy := fieldpolicy.New(role.FieldPermissions)
			if policy.AnyHiddenData() {
				return fmt.Errorf("new tenant admin role must not hide any field, got %v", role.FieldPermissions)
			}
			for _, field := range []string{"email", "phone"} {
				if !policy.CanEdit("system:user", field) {
					return fmt.Errorf("new tenant admin role must edit system:user.%s, got %v", field, role.FieldPermissions)
				}
			}
			return nil
		})
	})
}
