package org

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 上级部门 ID 为负数时既不是顶级也不是已有部门，会绕过“只有全部数据范围能建顶级部门”的检查，直接按参数错误拒绝。
func TestDeptRejectsNegativeParentIdPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:dept:add", "system:dept:edit"}); err != nil {
			return err
		}
		attempts := []struct {
			name string
			run  func() error
		}{
			{name: "create", run: func() error {
				return NewDeptService().Create(ctx, &model.DeptCreateInput{Pid: -1, Name: fmt.Sprintf("负数上级%d", snowflake.GenID()), Status: 1})
			}},
			{name: "move", run: func() error {
				return NewDeptService().Update(ctx, &model.DeptUpdateInput{Id: child, DeptCreateInput: model.DeptCreateInput{Pid: -1, Name: fmt.Sprintf("负数上级移动%d", child), Status: 1}})
			}},
		}
		for _, attempt := range attempts {
			err := attempt.run()
			if err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
				return fmt.Errorf("%s with a negative parent id must be rejected as invalid input, got %v", attempt.name, err)
			}
		}
		return nil
	})
}

// 部门列表会显示负责人的姓名：新设或更换的负责人必须在操作人的数据范围内；负责人没变时只改部门信息，不重新检查。
func TestDeptLeaderMustBeVisibleToTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:dept:edit"}); err != nil {
			return err
		}
		// f.User 不属于任何部门，在操作人的数据范围之外。
		outside := &model.DeptUpdateInput{Id: child, DeptCreateInput: model.DeptCreateInput{Pid: parent, Name: fmt.Sprintf("范围外负责人%d", child), LeaderUserId: f.User, Status: 1}}
		if err := NewDeptService().Update(ctx, outside); err == nil || gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("a leader outside the operator's data scope must be rejected, got %v", err)
		}
		inside := &model.DeptUpdateInput{Id: child, DeptCreateInput: model.DeptCreateInput{Pid: parent, Name: fmt.Sprintf("范围内负责人%d", child), LeaderUserId: f.Actor, Status: 1}}
		if err := NewDeptService().Update(ctx, inside); err != nil {
			return fmt.Errorf("a leader inside the operator's data scope must be accepted, got %v", err)
		}
		// 负责人由更大范围的管理员设置，范围受限的操作人只改部门名称时保持原负责人。
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: child, TenantId: consts.DefaultTenantId}).Data(do.AdminDept{LeaderUserId: f.User}).Update(); err != nil {
			return err
		}
		kept := &model.DeptUpdateInput{Id: child, DeptCreateInput: model.DeptCreateInput{Pid: parent, Name: fmt.Sprintf("保留负责人%d", child), LeaderUserId: f.User, Status: 1}}
		if err := NewDeptService().Update(ctx, kept); err != nil {
			return fmt.Errorf("keeping an unchanged leader must not re-check the data scope, got %v", err)
		}
		return nil
	})
}

// 移动部门时，每一层下级的路径和层级都要跟着换到新的上级下面：路径断了，下级就会从「本部门及下级」的数据范围和成员列表里消失。
func TestMovingADeptCarriesItsDescendantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:edit"}); err != nil {
			return err
		}
		top, moved, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		target, leaf, deepLeaf := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, dept := range []do.AdminDept{
			{Id: target, Pid: top, Level: 2, TreePath: fmt.Sprintf("0/%d/", top)},
			{Id: leaf, Pid: moved, Level: 3, TreePath: fmt.Sprintf("0/%d/%d/", top, moved)},
			{Id: deepLeaf, Pid: leaf, Level: 4, TreePath: fmt.Sprintf("0/%d/%d/%d/", top, moved, leaf)},
		} {
			dept.TenantId, dept.Name, dept.Status = consts.DefaultTenantId, fmt.Sprintf("移动测试%d", dept.Id), 1
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(dept).Insert(); err != nil {
				return err
			}
		}
		moves := []struct {
			name   string
			pid    int64
			level  int
			prefix string
		}{
			{"移到更深一层", target, 3, fmt.Sprintf("0/%d/%d/", top, target)},
			{"移到顶级", 0, 1, "0/"},
		}
		for _, move := range moves {
			if err := NewDeptService().Update(ctx, &model.DeptUpdateInput{Id: moved, DeptCreateInput: model.DeptCreateInput{Pid: move.pid, Name: fmt.Sprintf("移动%d", moved), Status: 1}}); err != nil {
				return fmt.Errorf("%s: %w", move.name, err)
			}
			for _, want := range []struct {
				id    int64
				level int
				path  string
			}{
				{moved, move.level, move.prefix},
				{leaf, move.level + 1, fmt.Sprintf("%s%d/", move.prefix, moved)},
				{deepLeaf, move.level + 2, fmt.Sprintf("%s%d/%d/", move.prefix, moved, leaf)},
			} {
				got, err := dao.AdminDept.Ctx(ctx).TX(tx).Fields("level,tree_path").Where(do.AdminDept{Id: want.id, TenantId: consts.DefaultTenantId}).One()
				if err != nil {
					return err
				}
				if got["level"].Int() != want.level || got["tree_path"].String() != want.path {
					return fmt.Errorf("%s: dept %d is at level %d path %q, want level %d path %q", move.name, want.id, got["level"].Int(), got["tree_path"].String(), want.level, want.path)
				}
			}
		}
		return nil
	})
}
