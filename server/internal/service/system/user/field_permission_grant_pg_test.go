package user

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
	systemrole "vogo/internal/service/system/role"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func editRoleFields(ctx context.Context, tx gdb.TX, roleId int64, codes []string) error {
	role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId, TenantId: consts.DefaultTenantId}).Fields("name,code,data_scope").One()
	if err != nil {
		return err
	}
	return systemrole.New().Update(ctx, &model.RoleUpdateInput{Id: roleId, RoleCreateInput: model.RoleCreateInput{Name: role["name"].String(), Code: role["code"].String(), DataScope: role["data_scope"].Int(), Status: 1, FieldPermissions: codes}})
}

// 字段权限和菜单、数据范围一样有授予上限：非内置管理员放宽角色的字段、授予字段更宽的角色时都不能超出自己的字段权限。
func TestFieldGrantsCannotExceedTheOperatorsFieldModesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit", "system:user:edit"}); err != nil {
			return err
		}
		actorRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole.Int64(), "system:user.realName:hidden"); err != nil {
			return err
		}
		role, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, role, "system:user.realName:hidden"); err != nil {
			return err
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.realName:hidden", "system:user.phone:editable"}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("granting a field mode wider than the operator's must be rejected, got %v", err)
		}
		if err := editRoleFields(ctx, tx, role, []string{}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("removing a hidden rule beyond the operator's own mode must be rejected, got %v", err)
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.realName:hidden", "system:user.phone:hidden"}); err != nil {
			return fmt.Errorf("keeping or tightening field modes must be allowed, got %v", err)
		}

		wide, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, wide, "system:user.phone:readonly"); err != nil {
			return err
		}
		// 账号按所有生效角色合并后比较：只持有这个角色的新账号字段比操作人宽，不能创建。
		if err := Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("field_grant_%d", wide), Password: "Field-Grant-8261!", Status: 1, RoleIds: []int64{wide}}); err == nil || !strings.Contains(err.Error(), "超出自己的字段权限") {
			return fmt.Errorf("granting a role with wider fields must be rejected, got %v", err)
		}

		// 内置管理员是租户字段配置的最终权限人，按租户可授权目录授予。
		adminRole, err := bizfixture.BuiltinPlatformAdminRoleID(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: adminRole}).Insert(); err != nil {
			return err
		}
		if err := editRoleFields(ctx, tx, role, []string{"system:user.phone:editable"}); err != nil {
			return fmt.Errorf("a builtin administrator must configure fields within the tenant catalog, got %v", err)
		}
		return nil
	})
}

// fieldCeilingFixture 操作人看不到姓名（姓名默认可编辑）；ordinary 是没写字段规则的普通角色，restricted 隐藏姓名和手机号。
type fieldCeilingFixture struct {
	ordinary, restricted int64
}

func setupFieldCeilingFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (fieldCeilingFixture, error) {
	var fc fieldCeilingFixture
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit", "system:user:edit", "system:user:resetPwd"}); err != nil {
		return fc, err
	}
	actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return fc, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
		return fc, err
	}
	if fc.ordinary, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return fc, err
	}
	if fc.restricted, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return fc, err
	}
	return fc, bizfixture.SetRoleFieldPermissions(ctx, tx, fc.restricted, "system:user.realName:hidden", "system:user.phone:hidden")
}

// 没写字段规则的角色按字段默认模式生效：操作人看不到默认可见的字段时，不能新建这样的角色，
// 也不能用现成的普通角色建账号，只持普通角色的同事也不能被重置密码，否则登录后就能看到这个字段。
// 被拒绝的操作在请求事务里整体回滚，所以每种操作单独一个夹具事务。
func TestDefaultFieldModesCannotExceedTheOperatorPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, fieldCeilingFixture) error
		reason string
	}{
		{"create a role without field rules", func(ctx context.Context, _ gdb.TX, _ fieldCeilingFixture) error {
			code := fmt.Sprintf("ceiling_role_%d", snowflake.GenID())
			return systemrole.New().Create(ctx, &model.RoleCreateInput{Name: "默认字段角色", Code: code, DataScope: systemaccess.DataScopeSelf, Status: 1})
		}, "超出自己的字段权限"},
		{"create an account with an ordinary role", func(ctx context.Context, _ gdb.TX, fc fieldCeilingFixture) error {
			return Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("ceiling_user_%d", snowflake.GenID()), Password: "Field-Ceiling-8261!", Status: 1, RoleIds: []int64{fc.ordinary}})
		}, "超出自己的字段权限"},
		{"reset the password of a colleague holding an ordinary role", func(ctx context.Context, tx gdb.TX, fc fieldCeilingFixture) error {
			colleague, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, fc.ordinary)
			if err != nil {
				return err
			}
			return Default().ResetPassword(ctx, []int64{colleague}, "Field-Ceiling-8261!", "")
		}, "超出你的权限范围"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				fc, err := setupFieldCeilingFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, fc); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s must be rejected by the field ceiling, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
}

// 账号的字段权限按所有生效角色合并后最严格的取值：其他角色已经收紧的字段，不因某个角色单独更宽就判为超出。
func TestAccountFieldCeilingComparesTheMergedModesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fc, err := setupFieldCeilingFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := Default().Create(ctx, &model.UserCreateInput{Username: fmt.Sprintf("ceiling_user_%d", snowflake.GenID()), Password: "Field-Ceiling-8261!", Status: 1, RoleIds: []int64{fc.restricted}}); err != nil {
			return fmt.Errorf("creating an account whose fields stay within the operator must be allowed, got %v", err)
		}
		phoneReadonly, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, phoneReadonly, "system:user.phone:readonly"); err != nil {
			return err
		}
		// 单看 phoneReadonly，手机号比操作人宽；合并 restricted 后手机号和姓名都隐藏，账号没有超出操作人。
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, fc.ordinary, phoneReadonly, fc.restricted)
		if err != nil {
			return err
		}
		if err := Default().ResetPassword(ctx, []int64{target}, "Field-Ceiling-8261!", ""); err != nil {
			return fmt.Errorf("an account whose merged fields stay within the operator must be manageable, got %v", err)
		}
		return nil
	})
}
