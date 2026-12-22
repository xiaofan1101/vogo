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

// 部门树只在负责人位于操作人数据范围内时显示负责人姓名；范围外的负责人只保留 ID，编辑部门时不会被清掉。
func TestDeptListHidesLeadersOutsideTheOperatorsScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, child, other := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		rows := []do.AdminDept{
			{Id: own, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("负责人范围%d", own), Status: 1},
			{Id: child, TenantId: consts.DefaultTenantId, Pid: own, Level: 2, TreePath: fmt.Sprintf("0/%d/", own), Name: fmt.Sprintf("负责人下级%d", child), Status: 1},
			{Id: other, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("负责人范围外%d", other), Status: 1},
		}
		for _, row := range rows {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		outsider, err := bizfixture.InsertGrantEffectUser(ctx, tx, other)
		if err != nil {
			return err
		}
		insider, err := bizfixture.InsertGrantEffectUser(ctx, tx, own)
		if err != nil {
			return err
		}
		for dept, leader := range map[int64]int64{own: outsider, child: insider} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: dept, TenantId: consts.DefaultTenantId}).Data(do.AdminDept{LeaderUserId: leader}).Update(); err != nil {
				return err
			}
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, own); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDeptAndChildren, []string{"system:dept:list"}); err != nil {
			return err
		}
		tree, err := NewDeptService().List(ctx, model.DeptListInput{Ids: []int64{own, child, other}})
		if err != nil {
			return err
		}
		ownDept, childDept := bizfixture.FindDeptByName(tree.Items, rows[0].Name.(string)), bizfixture.FindDeptByName(tree.Items, rows[1].Name.(string))
		if bizfixture.FindDeptByName(tree.Items, rows[2].Name.(string)) != nil {
			return fmt.Errorf("echoing ids must not return departments outside the scope, got %+v", tree.Items)
		}
		if ownDept == nil || childDept == nil {
			return fmt.Errorf("both departments in scope must be listed, got %+v", tree)
		}
		if ownDept.LeaderUserId != outsider || ownDept.LeaderUserName != "" {
			return fmt.Errorf("a leader outside the scope must keep only the ID, got id=%d name=%q", ownDept.LeaderUserId, ownDept.LeaderUserName)
		}
		if childDept.LeaderUserId != insider || childDept.LeaderUserName == "" {
			return fmt.Errorf("a leader inside the scope must show the name, got id=%d name=%q", childDept.LeaderUserId, childDept.LeaderUserName)
		}

		// 按负责人姓名搜索与显示一致：范围外负责人的姓名搜不出它负责的部门，关键字和「更多筛选」都一样。
		outsiderName, insiderName := fmt.Sprintf("范围外负责人%d", outsider), fmt.Sprintf("范围内负责人%d", insider)
		for id, name := range map[int64]string{outsider: outsiderName, insider: insiderName} {
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{RealName: name}).Update(); err != nil {
				return err
			}
		}
		for _, input := range []model.DeptListInput{{Keyword: outsiderName}, {Filters: fmt.Sprintf(`{"leaderUserName":%q}`, outsiderName)}} {
			found, err := NewDeptService().List(ctx, input)
			if err != nil {
				return err
			}
			if len(found.Items) != 0 {
				return fmt.Errorf("searching %+v by a leader outside the scope must find nothing, got %+v", input, found.Items)
			}
		}
		for _, input := range []model.DeptListInput{{Keyword: insiderName}, {Filters: fmt.Sprintf(`{"leaderUserName":%q}`, insiderName)}} {
			found, err := NewDeptService().List(ctx, input)
			if err != nil {
				return err
			}
			if len(found.Items) != 1 || found.Items[0].Id != child {
				return fmt.Errorf("searching %+v by a leader inside the scope must find the department, got %+v", input, found.Items)
			}
		}
		return nil
	})
}
