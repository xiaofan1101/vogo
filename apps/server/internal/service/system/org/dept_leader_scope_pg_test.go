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
		tree, err := NewDeptService().List(ctx)
		if err != nil {
			return err
		}
		ownDept, childDept := bizfixture.FindDeptByName(tree, rows[0].Name.(string)), bizfixture.FindDeptByName(tree, rows[1].Name.(string))
		if ownDept == nil || childDept == nil {
			return fmt.Errorf("both departments in scope must be listed, got %+v", tree)
		}
		if ownDept.LeaderUserId != outsider || ownDept.LeaderUserName != "" {
			return fmt.Errorf("a leader outside the scope must keep only the ID, got id=%d name=%q", ownDept.LeaderUserId, ownDept.LeaderUserName)
		}
		if childDept.LeaderUserId != insider || childDept.LeaderUserName == "" {
			return fmt.Errorf("a leader inside the scope must show the name, got id=%d name=%q", childDept.LeaderUserId, childDept.LeaderUserName)
		}
		return nil
	})
}
