package identity

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/base/pgmodel"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// insertSyncRunItems 写入一个已完成的同步批次和它的逐项明细，明细按“对象类型:外部 ID”给出。
func insertSyncRunItems(ctx context.Context, tx gdb.TX, sourceID int64, items ...string) (int64, error) {
	tenant := consts.DefaultTenantId
	runID := snowflake.GenID()
	if err := pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: runID, TenantId: tenant, SourceId: sourceID, SourceVersion: 1, Mode: "preview", Status: "ready"}).Insert()); err != nil {
		return 0, err
	}
	for _, item := range items {
		objectType, externalID, _ := strings.Cut(item, ":")
		if err := pgmodel.RequireOne(dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncItem{Id: snowflake.GenID(), TenantId: tenant, RunId: runID, ObjectType: objectType, ExternalId: externalID, Name: externalID, Action: "update"}).Insert()); err != nil {
			return 0, err
		}
	}
	return runID, nil
}

func insertSyncOrgUnit(ctx context.Context, tx gdb.TX, sourceID int64, externalID string, deptID int64) error {
	return pgmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Data(do.AdminIdentityOrgUnit{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, SourceId: sourceID, ExternalId: externalID, ExternalName: externalID, DeptId: deptID, Status: "active"}).Insert())
}

func listedSyncItems(ctx context.Context, runID int64) (string, int, error) {
	items, total, err := IdentitySource().Items(ctx, model.IdentityQuery{RunId: runID})
	if err != nil {
		return "", 0, err
	}
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.ObjectType+":"+item.ExternalId)
	}
	sort.Strings(keys)
	return strings.Join(keys, ","), total, nil
}

// 同步明细和组织单元按操作人的数据范围过滤：人员按员工主部门（人事源）或绑定账号（登录源），部门按映射到的本地部门；
// 归属不到部门的明细（新出现的人员、未映射的部门）只有全部数据范围能看到。
func TestIdentitySyncDetailsFollowDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		inside, outside := snowflake.GenID(), snowflake.GenID()
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:identity-source:list"}); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Data(do.AdminUser{DeptId: inside}).Update()); err != nil {
			return err
		}
		hrSource, loginSource := snowflake.GenID(), snowflake.GenID()
		for source, kind := range map[int64]string{hrSource: "moka", loginSource: "ldap"} {
			if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source, TenantId: tenant, Kind: kind, Name: "同步范围回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
				return err
			}
		}
		if err := insertGuardHREmployee(ctx, tx, hrSource, guardHREmployee{externalID: "hr-inside", primaryDept: inside, departments: map[string]int64{"dept-inside": inside}}); err != nil {
			return err
		}
		if err := insertGuardHREmployee(ctx, tx, hrSource, guardHREmployee{externalID: "hr-outside", primaryDept: outside, departments: map[string]int64{"dept-outside": outside}}); err != nil {
			return err
		}
		for externalID, dept := range map[string]int64{"dept-inside": inside, "dept-outside": outside} {
			if err := insertSyncOrgUnit(ctx, tx, hrSource, externalID, dept); err != nil {
				return err
			}
		}
		hrRun, err := insertSyncRunItems(ctx, tx, hrSource, "user:hr-inside", "user:hr-outside", "user:hr-new", "department:dept-inside", "department:dept-outside", "department:dept-new")
		if err != nil {
			return err
		}
		insideUser, err := bizfixture.InsertGrantEffectUser(ctx, tx, inside)
		if err != nil {
			return err
		}
		for external, user := range map[string]int64{"unbound": 0, "bound-inside": insideUser, "bound-outside": f.User} {
			row := do.AdminExternalIdentity{Id: snowflake.GenID(), TenantId: tenant, SourceId: loginSource, ExternalId: external, Username: external, Status: "active"}
			if user > 0 {
				row.UserId = user
			}
			if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(row).Insert()); err != nil {
				return err
			}
		}
		loginRun, err := insertSyncRunItems(ctx, tx, loginSource, "user:unbound", "user:bound-inside", "user:bound-outside", "user:login-new")
		if err != nil {
			return err
		}

		if listed, total, err := listedSyncItems(ctx, hrRun); err != nil || total != 2 || listed != "department:dept-inside,user:hr-inside" {
			return fmt.Errorf("HR sync details must only show employees and departments inside the data scope, got total=%d listed=%s err=%v", total, listed, err)
		}
		if listed, total, err := listedSyncItems(ctx, loginRun); err != nil || total != 2 || listed != "user:bound-inside,user:unbound" {
			return fmt.Errorf("login sync details must follow the account list rules, got total=%d listed=%s err=%v", total, listed, err)
		}
		units, err := IdentitySource().OrganizationUnits(ctx, hrSource)
		if err != nil {
			return err
		}
		if len(units) != 1 || units[0].ExternalId != "dept-inside" {
			return fmt.Errorf("organization units must only include those mapped inside the data scope, got %+v", units)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:identity-source:list"}); err != nil {
			return err
		}
		if _, total, err := listedSyncItems(ctx, hrRun); err != nil || total != 6 {
			return fmt.Errorf("the all-data scope must see every sync detail, got total=%d err=%v", total, err)
		}
		if units, err := IdentitySource().OrganizationUnits(ctx, hrSource); err != nil || len(units) != 2 {
			return fmt.Errorf("the all-data scope must see every organization unit, got %d (%v)", len(units), err)
		}
		return nil
	})
}

// 同步明细里人员的名称是目录账号的显示名，与账号姓名是同一个值：看不到账号姓名的操作人，明细里也看不到。
func TestIdentitySyncDetailsHidePersonNamesTheOperatorCannotViewPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:identity-source:list"}); err != nil {
			return err
		}
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden"); err != nil {
			return err
		}
		source := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source, TenantId: consts.DefaultTenantId, Kind: "ldap", Name: "同步姓名回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		runID, err := insertSyncRunItems(ctx, tx, source, "user:zhang-san", "department:sales")
		if err != nil {
			return err
		}
		items, _, err := IdentitySource().Items(ctx, model.IdentityQuery{RunId: runID})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.ObjectType == "user" && item.Name != "" {
				return fmt.Errorf("a person's name must be hidden from an operator who cannot view account names, got %q", item.Name)
			}
			if item.ObjectType == "department" && item.Name == "" {
				return fmt.Errorf("department names are not account fields and stay visible, got %+v", item)
			}
		}
		return nil
	})
}
