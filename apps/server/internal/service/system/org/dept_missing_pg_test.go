package org

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 部门编号不存在（传错或刚被别人删掉）时，启用停用要提示「部门不存在」。
// 修复前检查是否同步部门的查询把数据库的「没有行」原样返回，接口报 500「系统内部错误」。
func TestDeptStatusReportsMissingDeptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := Dept().SetStatus(ctx, []int64{snowflake.GenID()}, consts.StatusDisabled)
		return bizfixture.ExpectClientError(err, "dept.not_found")
	})
}

// 删除不存在的部门同样提示「部门不存在」，不报 500。
func TestDeptDeleteReportsMissingDeptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := Dept().Delete(ctx, []int64{snowflake.GenID()})
		return bizfixture.ExpectClientError(err, "dept.not_found")
	})
}
