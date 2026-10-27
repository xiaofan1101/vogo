package system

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
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func insertScopedRole(ctx context.Context, tx gdb.TX, scope int, deptIds ...int64) (int64, error) {
	id := utility.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "范围角色", Code: fmt.Sprintf("scope_role_%d", id), DataScope: scope, Status: 1}).Insert(); err != nil {
		return 0, err
	}
	for _, dept := range deptIds {
		if _, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Data(do.AdminRoleDept{Id: utility.GenID(), TenantId: consts.DefaultTenantId, RoleId: id, DeptId: dept}).Insert(); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// 只能管理本部门数据的管理员，不能通过分配角色给任何人（包括自己）超出自己范围的数据权限。
func TestRoleAssignmentCannotExceedTheOperatorsDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		wide, err := insertScopedRole(ctx, tx, DataScopeAll)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:user:list", "system:user:edit", "system:role:edit"}); err != nil {
			return err
		}
		actorRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		self, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		err = User().Edit(ctx, &model.UserEditInput{Id: f.Actor, Username: self["username"].String(), RealName: self["real_name"].String(),
			Status: self["status"].Int(), RoleIds: []int64{actorRole.Int64(), wide}})
		if err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("a self-scoped operator must not grant themselves an all-data role, got %v", err)
		}
		if err := Role().AddMembers(ctx, wide, []int64{f.Actor}); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("adding role members must apply the same limit, got %v", err)
		}
		return nil
	})
}

// 已有的、超出操作人范围的授权（由更大权限的管理员给出）不妨碍其他内容的修改；只有新增的授权才校验。
func TestExistingGrantsOutsideTheOperatorsScopeDoNotBlockEditsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 1)
		if err != nil {
			return err
		}
		target := ids[0]
		if _, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Data(do.AdminUserDataScope{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: target, DeptId: 2}).Insert(); err != nil {
			return err
		}
		wide, err := insertScopedRole(ctx, tx, DataScopeAll)
		if err != nil {
			return err
		}
		narrow, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:user:edit", "system:role:edit"}); err != nil {
			return err
		}

		if err := ensureUserDeptScopeChangeAssignableTx(ctx, tx, consts.DefaultTenantId, target, []int64{2}); err != nil {
			return fmt.Errorf("keeping an existing out-of-scope department must be allowed, got %v", err)
		}
		if err := ensureUserDeptScopeChangeAssignableTx(ctx, tx, consts.DefaultTenantId, target, []int64{2, 3}); err == nil {
			return fmt.Errorf("adding a department outside the operator's scope must still be rejected")
		}

		snapshot, err := loadRolePermissionSnapshotTx(ctx, tx, consts.DefaultTenantId, wide, false)
		if err != nil {
			return err
		}
		if err := ensureRoleDataScopeChangeAssignable(ctx, snapshot, DataScopeAll, nil); err != nil {
			return fmt.Errorf("keeping a role's existing all-data scope must be allowed, got %v", err)
		}
		snapshot, err = loadRolePermissionSnapshotTx(ctx, tx, consts.DefaultTenantId, narrow, false)
		if err != nil {
			return err
		}
		if err := ensureRoleDataScopeChangeAssignable(ctx, snapshot, DataScopeAll, nil); err == nil {
			return fmt.Errorf("widening a role to all data must still be rejected")
		}
		return nil
	})
}
