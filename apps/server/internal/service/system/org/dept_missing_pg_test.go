package org

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 部门编号不存在（传错或刚被别人删掉）时，启用停用要提示「部门不存在」。
// 修复前检查是否同步部门的查询把数据库的「没有行」原样返回，接口报 500「系统内部错误」。
func TestDeptStatusReportsMissingDeptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := NewDeptService().SetStatus(ctx, []int64{snowflake.GenID()}, consts.StatusDisabled)
		return bizfixture.ExpectClientError(err, "dept.not_found")
	})
}

// 删除不存在的部门同样提示「部门不存在」，不报 500。
func TestDeptDeleteReportsMissingDeptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := NewDeptService().Delete(ctx, []int64{snowflake.GenID()})
		return bizfixture.ExpectClientError(err, "dept.not_found")
	})
}

// 子部门可以移动到后来创建的部门下，子 ID 比父 ID 小也不能靠批量删除绕过引用检查。
func TestBatchDeptDeleteOnlyEmptyLeavesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:delete"}); err != nil {
			return err
		}
		_, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		parent, second := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{parent, second} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("批量删除%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: child, TenantId: consts.DefaultTenantId}).Data(do.AdminDept{Pid: parent, TreePath: fmt.Sprintf("0/%d/", parent)}).Update(); err != nil {
			return err
		}
		if err := NewDeptService().Delete(ctx, []int64{parent, child}); err == nil {
			return fmt.Errorf("cannot delete a parent and its child together")
		}
		if err := NewDeptService().Delete(ctx, []int64{second, child}); err != nil {
			return err
		}
		count, err := dao.AdminDept.Ctx(ctx).TX(tx).WhereIn("id", []int64{child, second, parent}).Count()
		if err != nil || count != 1 {
			return fmt.Errorf("only the parent should remain: %d, %v", count, err)
		}
		return nil
	})
}
