package system

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertDeptTree 建一个顶级部门和它的一个下级部门。
func insertDeptTree(ctx context.Context, tx gdb.TX) (parent, child int64, err error) {
	parent, child = utility.GenID(), utility.GenID()
	rows := []do.AdminDept{
		{Id: parent, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("范围上级%d", parent), Status: 1},
		{Id: child, TenantId: consts.DefaultTenantId, Pid: parent, Level: 2, TreePath: fmt.Sprintf("0/%d/", parent), Name: fmt.Sprintf("范围下级%d", child), Status: 1},
	}
	for _, row := range rows {
		if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
			return 0, 0, err
		}
	}
	return parent, child, nil
}

func setActorDept(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, deptId int64) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: deptId}).Update()
	return err
}

// “本部门”“本部门及以下”是相对范围，同样不能超出操作人自己的范围，否则“仅本人”的管理员能把自己升到整棵部门树。
func TestRelativeRoleScopesCannotExceedTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:user:edit", "system:role:edit"}); err != nil {
			return err
		}
		deptRole, err := insertScopedRole(ctx, tx, DataScopeDept)
		if err != nil {
			return err
		}
		if err := Role().AddMembers(ctx, deptRole, []int64{f.Actor}); err == nil || !strings.Contains(err.Error(), "超出自己范围") {
			return fmt.Errorf("a self-scoped operator must not join a department-scoped role, got %v", err)
		}
		selfRole, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		snapshot, err := loadRolePermissionSnapshotTx(ctx, tx, consts.DefaultTenantId, selfRole, false)
		if err != nil {
			return err
		}
		if err := ensureRoleDataScopeChangeAssignable(ctx, snapshot, DataScopeDeptAndChildren, nil); err == nil || !strings.Contains(err.Error(), "超出自己范围") {
			return fmt.Errorf("widening a self role to department and children must be rejected, got %v", err)
		}
		if err := ensureRoleDataScopeChangeAssignable(ctx, snapshot, DataScopeSelf, nil); err != nil {
			return fmt.Errorf("keeping the role's scope must be allowed, got %v", err)
		}

		parent, _, err := insertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := setActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:role:edit"}); err != nil {
			return err
		}
		snapshot, err = loadRolePermissionSnapshotTx(ctx, tx, consts.DefaultTenantId, deptRole, false)
		if err != nil {
			return err
		}
		if err := ensureRoleDataScopeChangeAssignable(ctx, snapshot, DataScopeDeptAndChildren, nil); err == nil {
			return fmt.Errorf("a department-scoped operator must not widen a role to department and children")
		}
		if err := EnsureRoleDataScopeAssignable(ctx, DataScopeDept, nil); err != nil {
			return fmt.Errorf("granting a scope equal to the operator's must be allowed, got %v", err)
		}
		return nil
	})
}

// 补充部门生效时包含全部下级部门，授权时也要按下级部门一起校验。
func TestExtraDepartmentGrantsIncludeTheirChildrenPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := insertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := setActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:user:edit"}); err != nil {
			return err
		}
		if err := EnsureDeptScopeGrantAssignable(ctx, []int64{parent}); err == nil {
			return fmt.Errorf("a department-only operator must not grant a department whose children are outside the scope")
		}
		if err := EnsureRoleDataScopeAssignable(ctx, DataScopeDept, []int64{parent}); err == nil {
			return fmt.Errorf("custom role departments must apply the same child rule")
		}
		if err := EnsureDeptScopeGrantAssignable(ctx, []int64{child}); err == nil {
			return fmt.Errorf("a child department outside the scope must be rejected")
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDeptAndChildren, []string{"system:user:edit"}); err != nil {
			return err
		}
		if err := EnsureDeptScopeGrantAssignable(ctx, []int64{parent, child}); err != nil {
			return fmt.Errorf("departments inside the operator's tree must be grantable, got %v", err)
		}
		return nil
	})
}

// 启用停用的角色等同于重新授出它的菜单和数据范围，按授予角色的规则检查。
func TestReenablingARoleCannotReleaseGrantsBeyondTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:role:edit"}); err != nil {
			return err
		}
		wide, err := insertScopedRole(ctx, tx, DataScopeAll)
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: wide}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := Role().SetStatus(ctx, []int64{wide}, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "全部数据") {
			return fmt.Errorf("re-enabling an all-data role must be rejected for a self-scoped operator, got %v", err)
		}
		if err := Role().SetStatus(ctx, []int64{wide}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling must stay allowed, got %v", err)
		}

		narrow, err := insertScopedRole(ctx, tx, DataScopeSelf)
		if err != nil {
			return err
		}
		menuId := utility.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menuId, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("ReenableMenu%d", menuId), Title: "启用角色回归", Type: 3, AuthCode: fmt.Sprintf("reenable:test:%d", menuId), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: consts.DefaultTenantId, RoleId: narrow, MenuId: menuId}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: narrow}).Data(do.AdminRole{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := Role().SetStatus(ctx, []int64{narrow}, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "自己没有的菜单") {
			return fmt.Errorf("re-enabling a role with menus the operator lacks must be rejected, got %v", err)
		}
		return nil
	})
}

// 只有全部数据范围的人能新建顶级部门或把部门移到顶级；已经在顶级的部门可以照常修改。
func TestScopedOperatorsCannotCreateOrMoveTopLevelDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := insertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := setActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDeptAndChildren, []string{"system:dept:add", "system:dept:edit"}); err != nil {
			return err
		}
		if err := Dept().Edit(ctx, &model.DeptEditInput{Name: fmt.Sprintf("新顶级%d", utility.GenID()), Status: 1}); err == nil {
			return fmt.Errorf("a scoped operator must not create a top-level department")
		}
		if err := Dept().Edit(ctx, &model.DeptEditInput{Id: child, Name: "下级移到顶级", Status: 1}); err == nil {
			return fmt.Errorf("a scoped operator must not move a department to the top level")
		}
		if err := Dept().Edit(ctx, &model.DeptEditInput{Id: parent, Name: fmt.Sprintf("顶级改名%d", parent), Status: 1}); err != nil {
			return fmt.Errorf("editing an existing top-level department in scope must be allowed, got %v", err)
		}
		return nil
	})
}

// 把自己的有效期改到过去等同于停用当前账号。
func TestUsersCannotExpireTheirOwnAccountPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		self, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username,real_name,status").One()
		if err != nil {
			return err
		}
		roles, err := RoleIdsForUserTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		input := &model.UserEditInput{Id: f.Actor, Username: self["username"].String(), RealName: self["real_name"].String(),
			Status: self["status"].Int(), RoleIds: roles, ValidUntil: gtime.New(time.Now().Add(-time.Hour))}
		if err := User().Edit(ctx, input); err == nil || !strings.Contains(err.Error(), "不能停用当前登录账号") {
			return fmt.Errorf("expiring the current account must be rejected, got %v", err)
		}
		input.ValidUntil = nil
		input.ValidFrom = gtime.New(time.Now().Add(time.Hour))
		if err := User().Edit(ctx, input); err == nil || !strings.Contains(err.Error(), "不能停用当前登录账号") {
			return fmt.Errorf("delaying the current account must be rejected, got %v", err)
		}
		return nil
	})
}

// 移动部门会带上它的全部下级：下级不在操作人范围内时不能移动，否则移到补充部门下就把范围外的下级带进来。
// 上级没有变化时只改名称等信息，不需要上级部门的数据权限。
func TestDepartmentMovesFollowTheWholeSubtreePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, ownChild, err := insertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		extra, _, err := insertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := setActorDept(ctx, tx, f, own); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDept, []string{"system:dept:edit"}); err != nil {
			return err
		}
		if err := replaceUserDeptScopeIdsTx(ctx, tx, consts.DefaultTenantId, f.Actor, []int64{extra}, f.Actor); err != nil {
			return err
		}
		if err := Dept().Edit(ctx, &model.DeptEditInput{Id: own, Pid: extra, Name: fmt.Sprintf("带下级移动%d", own), Status: 1}); err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			return fmt.Errorf("moving a department whose children are outside the scope must be rejected, got %v", err)
		}

		if err := setActorDept(ctx, tx, f, ownChild); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeDeptAndChildren, []string{"system:dept:edit"}); err != nil {
			return err
		}
		if err := Dept().Edit(ctx, &model.DeptEditInput{Id: ownChild, Pid: own, Name: fmt.Sprintf("范围根改名%d", ownChild), Status: 1}); err != nil {
			return fmt.Errorf("renaming the root of the operator's scope without moving it must be allowed, got %v", err)
		}
		return nil
	})
}
