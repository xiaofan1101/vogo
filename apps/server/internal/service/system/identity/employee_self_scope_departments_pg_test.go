package identity

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 修复前“仅本人”范围加补充部门的操作人，在人员列表里能看到补充部门员工在范围外部门的任职（部门名、部门 ID）：
// 任职只对“本部门”“本部门及以下”按可见部门过滤，“仅本人”不过滤。现在与部门列表一致，只保留本人部门和补充部门的任职。
func TestSelfScopedEmployeeListHidesMembershipsOutsideTheScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "ldap", Name: "任职目录", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Kind: source.Kind, Name: source.Name, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{
			Departments: []directory.Department{{ID: "inside", Name: "范围内部门"}, {ID: "outside", Name: "范围外部门"}},
			Users:       []directory.User{{ID: "person", Username: fmt.Sprintf("multi_%d", source.Id), Name: "多任职员工", Active: true, DepartmentIDs: []string{"inside", "outside"}}},
		}
		org, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
		if err != nil {
			return err
		}
		cfg := directory.Config{Kind: "ldap", AllowedGroups: []string{"not-admitted"}}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], org, nil, false); err != nil {
			return err
		}
		var identity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id}).Scan(&identity); err != nil {
			return err
		}
		if _, err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: identity.EmployeeId}).Data(do.AdminEmployee{PrimaryDeptId: org["inside"], PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:dept:members"}); err != nil {
			return err
		}
		if _, err = dao.AdminUserDataScope.Ctx(ctx).TX(tx).Data(do.AdminUserDataScope{Id: snowflake.GenID(), TenantId: tenant, UserId: f.Actor, DeptId: org["inside"]}).Insert(); err != nil {
			return err
		}

		items, _, _, err := systemorg.NewEmployeeService().List(ctx, model.EmployeeQuery{DeptId: org["inside"], PageSize: 100})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.Id != identity.EmployeeId {
				continue
			}
			for _, membership := range item.Departments {
				if membership.DeptId == org["outside"] {
					return fmt.Errorf("a self-scoped operator must not see a membership outside the scope, got %+v", item.Departments)
				}
			}
			if len(item.Departments) != 1 || item.Departments[0].DeptId != org["inside"] {
				return fmt.Errorf("the membership inside the extra department must stay visible, got %+v", item.Departments)
			}
			return nil
		}
		return fmt.Errorf("the employee in the extra department must be listed, got %+v", items)
	})
}
