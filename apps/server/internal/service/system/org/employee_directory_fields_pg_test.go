package org

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 部门人员列表里目录员工的用户名、姓名与本地账号一样，受操作人对账号用户名、姓名字段的权限控制：
// 看不到时不输出，也不能用关键字搜出来。
func TestDirectoryEmployeeNamesFollowAccountFieldPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID, identityID, employeeID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		username, displayName := fmt.Sprintf("dir_person_%d", identityID), fmt.Sprintf("目录姓名%d", identityID)
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "目录字段回归", Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "person", EmployeeId: employeeID, Username: username, DisplayName: displayName}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID}).Insert()); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members"}); err != nil {
			return err
		}
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.username:hidden", "system:user.realName:hidden"); err != nil {
			return err
		}
		for _, keyword := range []string{username, displayName} {
			_, total, _, err := NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: keyword})
			if err != nil {
				return err
			}
			if total != 0 {
				return fmt.Errorf("hidden directory names must not be searchable, %q matched %d people", keyword, total)
			}
		}
		items, _, _, err := NewEmployeeService().List(ctx, model.EmployeeQuery{SourceId: sourceID})
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].Id != employeeID {
			return fmt.Errorf("the directory employee must still be listed, got %+v", items)
		}
		if items[0].Username != "" || items[0].DisplayName != "" {
			return fmt.Errorf("hidden directory names must not be returned, got username=%q name=%q", items[0].Username, items[0].DisplayName)
		}
		// 能看到的字段照常输出、照常搜索。
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
			return err
		}
		items, total, _, err := NewEmployeeService().List(ctx, model.EmployeeQuery{Keyword: username})
		if err != nil {
			return err
		}
		if total != 1 || len(items) != 1 || items[0].Username != username || items[0].DisplayName != "" {
			return fmt.Errorf("a visible directory username must be searchable and returned alone, got %d %+v", total, items)
		}
		return nil
	})
}
