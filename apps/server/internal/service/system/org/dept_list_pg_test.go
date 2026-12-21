package org

import (
	"context"
	"fmt"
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

// deptForest 是测试用的多层部门：两个顶层部门 a、b；a 下按排序有 a1、a2、a3，a1 下有 a11。
type deptForest struct{ a, a1, a2, a3, a11, b int64 }

func insertDeptForest(ctx context.Context, tx gdb.TX) (deptForest, error) {
	f := deptForest{snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()}
	rows := []do.AdminDept{
		{Id: f.a, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("分批甲%d", f.a), Sort: 1},
		{Id: f.b, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("分批乙%d", f.b), Sort: 2, Status: 2},
		{Id: f.a1, Pid: f.a, Level: 2, TreePath: fmt.Sprintf("0/%d/", f.a), Name: fmt.Sprintf("分批甲一%d", f.a1), Sort: 1},
		{Id: f.a2, Pid: f.a, Level: 2, TreePath: fmt.Sprintf("0/%d/", f.a), Name: fmt.Sprintf("分批甲二%d", f.a2), Sort: 2},
		{Id: f.a3, Pid: f.a, Level: 2, TreePath: fmt.Sprintf("0/%d/", f.a), Name: fmt.Sprintf("分批甲三%d", f.a3), Sort: 3},
		{Id: f.a11, Pid: f.a1, Level: 3, TreePath: fmt.Sprintf("0/%d/%d/", f.a, f.a1), Name: fmt.Sprintf("分批甲一一%d", f.a11), Sort: 1},
	}
	for _, row := range rows {
		row.TenantId = consts.DefaultTenantId
		if row.Status == nil {
			row.Status = 1
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
			return f, err
		}
	}
	return f, nil
}

func deptIdsOf(items []model.DeptItem) []int64 {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.Id
	}
	return ids
}

func findDept(items []model.DeptItem, id int64) *model.DeptItem {
	for i := range items {
		if items[i].Id == id {
			return &items[i]
		}
	}
	return nil
}

func pathIds(item *model.DeptItem) []int64 {
	ids := []int64{}
	for _, node := range item.TreePath {
		ids = append(ids, node.Id)
	}
	return ids
}

// 部门列表按上级分批返回：顶层、某个上级的直接下级按排序分页，搜索和按编号回显平铺返回并带上各级上级，任何一次都不返回整棵树。
func TestDeptListLoadsOneLevelAtATimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		forest, err := insertDeptForest(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:list"}); err != nil {
			return err
		}
		svc := NewDeptService()
		roots, err := svc.List(ctx, model.DeptListInput{})
		if err != nil {
			return err
		}
		a, b := findDept(roots.Items, forest.a), findDept(roots.Items, forest.b)
		if a == nil || b == nil || !a.HasChildren || b.HasChildren || findDept(roots.Items, forest.a1) != nil || len(a.TreePath) != 0 {
			return fmt.Errorf("roots must list only top-level departments with whether they have children, got %+v", roots.Items)
		}

		first, err := svc.List(ctx, model.DeptListInput{Pid: forest.a, PageSize: 2})
		if err != nil {
			return err
		}
		second, err := svc.List(ctx, model.DeptListInput{Pid: forest.a, Page: 2, PageSize: 2})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(first.Items)) != fmt.Sprint([]int64{forest.a1, forest.a2}) || first.Total != 3 ||
			fmt.Sprint(deptIdsOf(second.Items)) != fmt.Sprint([]int64{forest.a3}) || second.Total != 3 {
			return fmt.Errorf("children must be paged in sort order, got %v (%d) and %v (%d)", deptIdsOf(first.Items), first.Total, deptIdsOf(second.Items), second.Total)
		}
		if a1 := findDept(first.Items, forest.a1); a1 == nil || !a1.HasChildren || findDept(first.Items, forest.a2).HasChildren {
			return fmt.Errorf("children must tell whether they have children, got %+v", first.Items)
		}

		echoed, err := svc.List(ctx, model.DeptListInput{Ids: []int64{forest.a11, forest.b, snowflake.GenID()}})
		if err != nil {
			return err
		}
		a11 := findDept(echoed.Items, forest.a11)
		if len(echoed.Items) != 2 || a11 == nil || fmt.Sprint(pathIds(a11)) != fmt.Sprint([]int64{forest.a, forest.a1}) || a11.TreePath[1].Name == "" {
			return fmt.Errorf("echoing ids must return the existing departments with their ancestors, got %+v", echoed.Items)
		}

		found, err := svc.List(ctx, model.DeptListInput{Keyword: fmt.Sprintf("分批甲一一%d", forest.a11)})
		if err != nil {
			return err
		}
		if len(found.Items) != 1 || found.Items[0].Id != forest.a11 || len(found.Items[0].TreePath) != 2 {
			return fmt.Errorf("a keyword search must find the deep department with its path, got %+v", found.Items)
		}
		disabled, err := svc.List(ctx, model.DeptListInput{Status: 2, Filters: fmt.Sprintf(`{"name":"分批乙%d"}`, forest.b)})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(disabled.Items)) != fmt.Sprint([]int64{forest.b}) {
			return fmt.Errorf("status and list filters must narrow the search, got %+v", disabled.Items)
		}
		within, err := svc.List(ctx, model.DeptListInput{Within: forest.a1, Keyword: "分批"})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(within.Items)) != fmt.Sprint([]int64{forest.a1, forest.a11}) {
			return fmt.Errorf("within must keep only the department and its descendants, got %v", deptIdsOf(within.Items))
		}
		withinRoot, err := svc.List(ctx, model.DeptListInput{Within: forest.a1})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(withinRoot.Items)) != fmt.Sprint([]int64{forest.a1}) {
			return fmt.Errorf("within without a parent must start from the department itself, got %v", deptIdsOf(withinRoot.Items))
		}
		return nil
	})
}

// 数据范围受限时只看得到范围内的部门：上级不可见的部门当作顶层，从它开始逐级展开；搜索和回显都不返回范围外的部门和上级。
func TestDeptListStartsFromTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		forest, err := insertDeptForest(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, forest.a1); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:dept:list"}); err != nil {
			return err
		}
		svc := NewDeptService()
		roots, err := svc.List(ctx, model.DeptListInput{})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(roots.Items)) != fmt.Sprint([]int64{forest.a1}) || !roots.Items[0].HasChildren || roots.Items[0].CanReorder {
			return fmt.Errorf("the scope root must be the only root, got %+v", roots.Items)
		}
		children, err := svc.List(ctx, model.DeptListInput{Pid: forest.a1})
		if err != nil {
			return err
		}
		if fmt.Sprint(deptIdsOf(children.Items)) != fmt.Sprint([]int64{forest.a11}) {
			return fmt.Errorf("expanding the scope root must list its child, got %v", deptIdsOf(children.Items))
		}
		outside, err := svc.List(ctx, model.DeptListInput{Pid: forest.a})
		if err != nil {
			return err
		}
		if len(outside.Items) != 1 || outside.Items[0].Id != forest.a1 {
			return fmt.Errorf("children of an invisible parent must stay inside the scope, got %v", deptIdsOf(outside.Items))
		}
		echoed, err := svc.List(ctx, model.DeptListInput{Ids: []int64{forest.a, forest.a11, forest.b}})
		if err != nil {
			return err
		}
		if len(echoed.Items) != 1 || fmt.Sprint(pathIds(&echoed.Items[0])) != fmt.Sprint([]int64{forest.a1}) {
			return fmt.Errorf("echoing must skip departments and ancestors outside the scope, got %+v", echoed.Items)
		}
		found, err := svc.List(ctx, model.DeptListInput{Keyword: fmt.Sprintf("分批乙%d", forest.b)})
		if err != nil {
			return err
		}
		if len(found.Items) != 0 || found.Total != 0 {
			return fmt.Errorf("searching must not find departments outside the scope, got %+v", found.Items)
		}
		return nil
	})
}
