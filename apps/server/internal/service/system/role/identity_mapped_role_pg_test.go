package role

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
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// mappedRoleFixture 操作人数据范围是本部门，拥有一个本测试专用的按钮 menu；role 被身份源映射引用，
// 此刻没有任何成员（映射命中的账号可能已过期，也可能以后才登录），隐藏姓名。
type mappedRoleFixture struct {
	role, menu int64
}

func setupMappedRoleFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mapped bool) (mappedRoleFixture, error) {
	var mf mappedRoleFixture
	menuCode := fmt.Sprintf("test:mapped-role:%d", snowflake.GenID())
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:role:edit", menuCode}); err != nil {
		return mf, err
	}
	menu, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: 3, AuthCode: menuCode}).Fields("id").Value()
	if err != nil {
		return mf, err
	}
	mf.menu = menu.Int64()
	if mf.role, err = bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf); err != nil {
		return mf, err
	}
	if err := bizfixture.SetRoleFieldPermissions(ctx, tx, mf.role, "system:user.realName:hidden"); err != nil {
		return mf, err
	}
	if !mapped {
		return mf, nil
	}
	_, err = dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId,
		SourceId: snowflake.GenID(), ExternalGroup: "ops", RoleId: mf.role}).Insert()
	return mf, err
}

// editMappedRole 编辑角色，未改动的部分按原样提交。
func editMappedRole(ctx context.Context, mf mappedRoleFixture, change func(*model.RoleUpdateInput)) error {
	role, err := dao.AdminRole.Ctx(ctx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Id: mf.role}).Fields("name,code,data_scope,status").One()
	if err != nil {
		return err
	}
	req := &model.RoleUpdateInput{Id: mf.role, RoleCreateInput: model.RoleCreateInput{Name: role["name"].String(), Code: role["code"].String(), DataScope: role["data_scope"].Int(), Status: role["status"].Int()}}
	change(req)
	return New().Update(ctx, req)
}

// 映射会把角色授给身份源所有匹配的账号，包括此刻不是成员、已过期或以后才匹配的账号，成员范围检查数不到它们。
// 扩大被映射角色授出的内容或让它重新生效，与新增映射一样要求全部数据范围。每种操作单独一个夹具事务。
func TestExpandingAMappedRoleRequiresAllDataScopePostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, mappedRoleFixture) error
	}{
		{"add a menu", func(ctx context.Context, _ gdb.TX, mf mappedRoleFixture) error {
			return editMappedRole(ctx, mf, func(req *model.RoleUpdateInput) { req.MenuIds = []int64{mf.menu} })
		}},
		{"widen the data scope", func(ctx context.Context, _ gdb.TX, mf mappedRoleFixture) error {
			return editMappedRole(ctx, mf, func(req *model.RoleUpdateInput) { req.DataScope = systemaccess.DataScopeDept })
		}},
		{"loosen a field", func(ctx context.Context, _ gdb.TX, mf mappedRoleFixture) error {
			return editMappedRole(ctx, mf, func(req *model.RoleUpdateInput) { req.FieldPermissions = []string{} })
		}},
		{"re-enable it", func(ctx context.Context, tx gdb.TX, mf mappedRoleFixture) error {
			if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Id: mf.role}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
				return err
			}
			return New().SetStatus(ctx, []int64{mf.role}, consts.StatusEnabled)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				mf, err := setupMappedRoleFixture(ctx, tx, f, true)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, mf); err == nil || !strings.Contains(err.Error(), "全部数据范围") {
					return fmt.Errorf("%s on a mapped role must require the all-data scope, got %v", tc.name, err)
				}
				return nil
			})
			// 没有被映射的角色只受成员和授予上限约束，同样的改动照常允许。
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				mf, err := setupMappedRoleFixture(ctx, tx, f, false)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, mf); err != nil {
					return fmt.Errorf("%s on an unmapped role must stay allowed, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 收窄被映射的角色不会授出新内容，照常允许。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mf, err := setupMappedRoleFixture(ctx, tx, f, true)
		if err != nil {
			return err
		}
		if err := editMappedRole(ctx, mf, func(req *model.RoleUpdateInput) {
			req.FieldPermissions = []string{"system:user.realName:hidden", "system:user.username:hidden"}
		}); err != nil {
			return fmt.Errorf("narrowing a mapped role must stay allowed, got %v", err)
		}
		return nil
	})
}
