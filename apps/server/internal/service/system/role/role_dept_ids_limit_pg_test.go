package role

import (
	"context"
	"fmt"
	"slices"
	"strconv"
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

// maxDeptScansPerExpansion 一次部门校验或展开允许的 admin_dept 扫描次数：与提交的部门数无关。
const maxDeptScansPerExpansion = 3

// deptScanCount 返回当前事务里 admin_dept 被扫描的次数（顺序扫描与索引扫描之和），用来确认查询次数不随部门数增长。
func deptScanCount(tx gdb.TX) (int64, error) {
	value, err := tx.GetValue("SELECT COALESCE(SUM(seq_scan + COALESCE(idx_scan, 0)), 0) FROM pg_stat_xact_user_tables WHERE relname = 'admin_dept'")
	return value.Int64(), err
}

// insertDeptForest 建 roots 个顶级部门，每个带一个下级部门；返回顶级部门和全部部门。
func insertDeptForest(ctx context.Context, tx gdb.TX, roots int) (rootIds, allIds []int64, err error) {
	for range roots {
		root, child := snowflake.GenID(), snowflake.GenID()
		rows := []do.AdminDept{
			{Id: root, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("展开上级%d", root), Status: 1},
			{Id: child, TenantId: consts.DefaultTenantId, Pid: root, Level: 2, TreePath: fmt.Sprintf("0/%d/", root), Name: fmt.Sprintf("展开下级%d", child), Status: 1},
		}
		for _, row := range rows {
			if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return nil, nil, err
			}
		}
		rootIds = append(rootIds, root)
		allIds = append(allIds, root, child)
	}
	return rootIds, allIds, nil
}

func sameDeptIds(got, want []int64) bool {
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(got, want)
}

func randomDeptIds(count int) []int64 {
	ids := make([]int64, count)
	for i := range ids {
		ids[i] = snowflake.GenID()
	}
	return ids
}

// 角色自定义部门和范围预览都有数量上限，超出时在查库前拒绝。
func TestRoleDeptIdsAreCappedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tooMany := randomDeptIds(systemaccess.MaxRoleDeptIds + 1)
		err := New().Create(ctx, &model.RoleCreateInput{Name: "部门上限", Code: fmt.Sprintf("dept_cap_%d", snowflake.GenID()), DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled, DeptIds: tooMany})
		if err == nil || !strings.Contains(err.Error(), "最多") {
			return fmt.Errorf("saving a role with more than %d departments must be rejected, got %v", systemaccess.MaxRoleDeptIds, err)
		}
		if _, err := New().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: systemaccess.DataScopeDept, DeptIds: tooMany}); err == nil || !strings.Contains(err.Error(), "最多") {
			return fmt.Errorf("previewing more than %d departments must be rejected, got %v", systemaccess.MaxRoleDeptIds, err)
		}
		return nil
	})
}

// 数据范围受限的管理员保存角色时，先用一条查询确认部门都属于本租户再展开下级；不存在的部门不会逐个查库。
func TestRoleSaveRejectsUnknownDeptsBeforeExpandingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:role:edit"}); err != nil {
			return err
		}
		before, err := deptScanCount(tx)
		if err != nil {
			return err
		}
		err = New().Create(ctx, &model.RoleCreateInput{Name: "未知部门", Code: fmt.Sprintf("dept_unknown_%d", snowflake.GenID()), DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled, DeptIds: randomDeptIds(300)})
		if err == nil || !strings.Contains(err.Error(), "无部门数据权限") {
			return fmt.Errorf("departments outside the tenant must be rejected, got %v", err)
		}
		after, err := deptScanCount(tx)
		if err != nil {
			return err
		}
		if scans := after - before; scans > maxDeptScansPerExpansion {
			return fmt.Errorf("checking 300 unknown departments scanned admin_dept %d times", scans)
		}
		return nil
	})
}

// 展开补充部门的下级用一条查询完成：结果仍是提交的部门（不存在的也保留）加上全部下级，范围预览同样如此。
func TestDeptExpansionUsesOneQueryAndKeepsSemanticsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		roots, all, err := insertDeptForest(ctx, tx, 60)
		if err != nil {
			return err
		}
		missing := snowflake.GenID()
		before, err := deptScanCount(tx)
		if err != nil {
			return err
		}
		expanded, err := systemaccess.ExpandDeptIdsWithChildren(ctx, tx, consts.DefaultTenantId, append(slices.Clone(roots), missing, roots[0], 0))
		if err != nil {
			return err
		}
		after, err := deptScanCount(tx)
		if err != nil {
			return err
		}
		if !sameDeptIds(expanded, append(slices.Clone(all), missing)) {
			return fmt.Errorf("expanded departments = %v, want the submitted departments and their children", expanded)
		}
		if scans := after - before; scans > maxDeptScansPerExpansion {
			return fmt.Errorf("expanding 60 departments scanned admin_dept %d times", scans)
		}

		before = after
		preview, err := New().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: systemaccess.DataScopeDept, DeptIds: roots})
		if err != nil {
			return err
		}
		if after, err = deptScanCount(tx); err != nil {
			return err
		}
		if preview.ProposedDeptTotal != len(all) || preview.DepartmentTotal != len(all) || len(preview.Departments) != min(len(all), RoleScopePreviewDeptLimit) {
			return fmt.Errorf("preview counts = %d/%d with %d listed, want the %d selected departments and their children", preview.ProposedDeptTotal, preview.DepartmentTotal, len(preview.Departments), len(all))
		}
		for _, dept := range preview.Departments {
			value, err := strconv.ParseInt(dept.Id, 10, 64)
			if err != nil {
				return err
			}
			if !slices.Contains(all, value) || dept.Reason != "extra" {
				return fmt.Errorf("preview lists %+v, want only the selected departments and their children marked extra", dept)
			}
		}
		if scans := after - before; scans > maxDeptScansPerExpansion {
			return fmt.Errorf("previewing 60 departments scanned admin_dept %d times", scans)
		}
		return nil
	})
}
