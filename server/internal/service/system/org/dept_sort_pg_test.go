package org

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestDepartmentOrderNeedsTheWholeLocalGroupPostgres(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		scope    int
		source   int64
		writable bool
		allowed  bool
	}{
		{"local", systemaccess.DataScopeAll, 0, true, true},
		{"partial scope", systemaccess.DataScopeSelf, 0, true, false},
		{"managed sibling", systemaccess.DataScopeAll, 42, true, false},
		{"read only order", systemaccess.DataScopeAll, 0, false, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				if err := bizfixture.SetActorPermissions(ctx, tx, f, scenario.scope, []string{"system:dept:edit"}); err != nil {
					return err
				}
				parent, first, err := bizfixture.InsertDeptTree(ctx, tx)
				if err != nil {
					return err
				}
				second := snowflake.GenID()
				const tenant = consts.DefaultTenantId
				if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{
					Id: second, TenantId: tenant, Pid: parent, Level: 2, TreePath: fmt.Sprintf("0/%d/", parent),
					Name: fmt.Sprintf("同级部门%d", second), Status: 1, Sort: 5, IdentitySourceId: scenario.source,
				}).Insert(); err != nil {
					return err
				}
				if !scenario.writable {
					ctx = fieldpolicy.With(ctx, fieldpolicy.Policy{"system:dept.sort": "readonly"}, "system:dept")
				}
				err = NewDeptService().Sort(ctx, parent, []int64{first, second}, []int64{second, first})
				if (err == nil) != scenario.allowed {
					return fmt.Errorf("allowed=%v, order request returned %v", scenario.allowed, err)
				}
				rows, err := dao.AdminDept.Ctx(ctx).TX(tx).Fields("id,sort,updated_by").Where(do.AdminDept{Pid: parent, TenantId: tenant}).Order("sort ASC, id ASC").All()
				if err != nil {
					return err
				}
				if len(rows) != 2 {
					return fmt.Errorf("expected two siblings, got %d", len(rows))
				}
				if scenario.allowed {
					if rows[0]["id"].Int64() != second || rows[1]["id"].Int64() != first || rows[0]["updated_by"].Int64() != f.Actor {
						return fmt.Errorf("order or actor was not saved")
					}
				} else if rows[0]["id"].Int64() != first || rows[1]["sort"].Int() != 5 {
					return fmt.Errorf("rejected change modified the group")
				}
				return nil
			})
		})
	}
}
