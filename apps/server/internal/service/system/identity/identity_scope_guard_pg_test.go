package identity

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertGuardLDAPSource 建一个可以解密配置的 LDAP 身份源；地址不可达，任何网络请求都会失败。
func insertGuardLDAPSource(ctx context.Context, tx gdb.TX) (int64, error) {
	tenant := consts.DefaultTenantId
	id := snowflake.GenID()
	cfg := directory.Config{Kind: "ldap", LDAPURL: "ldaps://127.0.0.1:1", Flavor: "ad", BindDN: "cn=reader,dc=example", Secret: "reader-secret", UserBase: "dc=example",
		UserFilter: "(sAMAccountName={username})", IDAttr: "objectGUID", LoginAttr: "sAMAccountName", Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}}
	settings, err := identityJSON(ctx, tenant, id, IdentityConfigPurpose, cfg)
	if err != nil {
		return 0, err
	}
	return id, pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: tenant, Name: "测试连接回归", Kind: "ldap", Status: 1, Version: 1, Settings: settings}).Insert())
}

// 带账号密码的身份源测试同样在核对目录密码：与企业密码登录共用限流和失败锁定，凭据错误计入失败次数。
func TestIdentitySourceCredentialTestUsesTheLoginGatePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		ip := fmt.Sprintf("198.19.%d.%d", id%250, id/250%250)
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
		sourceID, err := insertGuardLDAPSource(ctx, tx)
		if err != nil {
			return err
		}
		username := fmt.Sprintf("ldap_probe_%d", id)
		for attempt := 0; attempt < 5; attempt++ {
			if _, err := IdentitySource().Test(ctx, sourceID, strings.ToUpper(username), ""); err == nil || !strings.Contains(err.Error(), "企业账号验证失败") {
				return fmt.Errorf("attempt %d must fail as a credential error, got %v", attempt, err)
			}
		}
		failures, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{TenantId: consts.DefaultTenantId, Username: username, Ip: ip, Status: 2, Msg: systemauditlog.IdentityLoginFailureKey}).Count()
		if err != nil {
			return err
		}
		if failures != 5 {
			return fmt.Errorf("credential failures in a connection test must be logged for the failure lock, got %d", failures)
		}
		if _, err := IdentitySource().Test(ctx, sourceID, username, "Guess-9274!"); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
			return fmt.Errorf("a locked account must be rejected before the directory is asked, got %v", err)
		}
		return nil
	})
}

// 角色映射会在登录和同步时授给身份源所有匹配的账号，包括操作人数据范围外的账号：新增映射和重新授出都要求全部数据范围。
func TestIdentityMappingGrantsRequireAllDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		narrow, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeSelf)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:identity-source:manage", "system:identity-source:mapping"}); err != nil {
			return err
		}
		if err := systemguard.EnsureRolesGrantableTx(ctx, tx, tenant, []int64{narrow}); err != nil {
			return fmt.Errorf("the role itself must be within the operator's grant ceiling: %v", err)
		}
		sourceID := snowflake.GenID()
		mappings := []model.IdentityMapping{{ExternalGroup: "ops", RoleId: narrow}}
		if err := EnsureIdentityMappingRolesGrantableTx(ctx, tx, tenant, sourceID, mappings, false); err == nil || !strings.Contains(err.Error(), "全部数据范围") {
			return fmt.Errorf("adding a mapping without the all-data scope must be rejected, got %v", err)
		}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "ldap", Name: "映射范围回归", Status: consts.StatusDisabled, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if _, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: sourceID, ExternalGroup: "ops", RoleId: narrow}).Insert(); err != nil {
			return err
		}
		if err := EnsureIdentityMappingRolesGrantableTx(ctx, tx, tenant, sourceID, mappings, false); err != nil {
			return fmt.Errorf("keeping existing mappings grants nothing new and must stay allowed, got %v", err)
		}
		if err := IdentitySource().SetStatus(ctx, sourceID, 1, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "全部数据范围") {
			return fmt.Errorf("re-enabling a source with mappings without the all-data scope must be rejected, got %v", err)
		}
		// 准入、组织等配置决定谁命中已有映射，保存启用中的带映射身份源同样要求全部数据范围；保存为停用或没有映射时不受限。
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, mappings, consts.StatusEnabled); err == nil || !strings.Contains(err.Error(), "全部数据范围") {
			return fmt.Errorf("saving an enabled source with mappings without the all-data scope must be rejected, got %v", err)
		}
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, mappings, consts.StatusDisabled); err != nil {
			return fmt.Errorf("saving a disabled source grants nothing and must stay allowed, got %v", err)
		}
		if err := ensureMappedSourceSaveScopeTx(ctx, tx, nil, consts.StatusEnabled); err != nil {
			return fmt.Errorf("a source without mappings grants no roles and must stay allowed, got %v", err)
		}
		return nil
	})
}

// 撤销绑定会让对方账号的企业登录立即失效，与绑定一样要求目标账号的权限不超出操作人。
func TestIdentityRevokeRequiresAManageableAccountPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		strong, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:delete")
		if err != nil {
			return err
		}
		target, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, strong)
		if err != nil {
			return err
		}
		sourceID, identityID := snowflake.GenID(), snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Kind: "oidc", Name: "撤销回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "victim", Username: "victim", UserId: target, Status: "active"}).Insert()); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:identity-source:bind"}); err != nil {
			return err
		}
		if err := IdentitySource().Revoke(ctx, identityID); err == nil || !strings.Contains(err.Error(), "超出") {
			return fmt.Errorf("revoking the binding of an account above the operator must be rejected, got %v", err)
		}
		status, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: identityID}).Fields("status").Value()
		if err != nil || status.String() != "active" {
			return fmt.Errorf("the binding must stay active, status=%v err=%v", status, err)
		}
		return nil
	})
}

type guardHREmployee struct {
	externalID, email, phone string
	primaryDept              int64
	departments              map[string]int64
}

// insertGuardHREmployee 直接写入一条人事员工记录：员工、外部身份（加密快照）和任职部门。
func insertGuardHREmployee(ctx context.Context, tx gdb.TX, sourceID int64, e guardHREmployee) error {
	tenant := consts.DefaultTenantId
	identityID, employeeID := snowflake.GenID(), snowflake.GenID()
	departmentIDs := make([]string, 0, len(e.departments))
	for external := range e.departments {
		departmentIDs = append(departmentIDs, external)
	}
	snapshot, err := identityJSON(ctx, tenant, identityID, IdentityEmployeePurpose, directory.User{ID: e.externalID, Username: e.externalID, Name: "人事员工", Email: e.email, Phone: e.phone, Active: true, DepartmentIDs: departmentIDs})
	if err != nil {
		return err
	}
	if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: employeeID, TenantId: tenant, PrimaryIdentityId: identityID, PrimaryDeptId: e.primaryDept, PrimaryMode: "manual"}).Insert()); err != nil {
		return err
	}
	if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identityID, TenantId: tenant, SourceId: sourceID, EmployeeId: employeeID, ExternalId: e.externalID, Username: e.externalID, DisplayName: "人事员工", Status: "active", Snapshot: snapshot}).Insert()); err != nil {
		return err
	}
	for external, dept := range e.departments {
		if err := pgmodel.RequireOne(dao.AdminEmployeeDepartment.Ctx(ctx).TX(tx).Data(do.AdminEmployeeDepartment{Id: snowflake.GenID(), TenantId: tenant, EmployeeId: employeeID, IdentityId: identityID, ExternalDeptId: external, DeptId: dept, Status: "active"}).Insert()); err != nil {
			return err
		}
	}
	return nil
}

// 企业登录账号列表与员工模块一致：人事源只返回数据范围内的员工，联系方式按字段权限脱敏，任职部门只保留范围内的；
// 登录源中已绑定到范围外账号的行不返回，未绑定的行保留供绑定时选择。
func TestIdentityAccountsFollowDataScopeAndFieldPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		inside, outside := snowflake.GenID(), snowflake.GenID()
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:identity-source:list"}); err != nil {
			return err
		}
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		// 邮箱、手机号默认隐藏：这里放开手机号、隐藏邮箱，确认两者分别按字段权限处理。
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.email:hidden", "system:user.phone:readonly"); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Data(do.AdminUser{DeptId: inside}).Update()); err != nil {
			return err
		}

		hrSource, loginSource := snowflake.GenID(), snowflake.GenID()
		for _, source := range []entity.AdminIdentitySource{{Id: hrSource, Kind: "moka"}, {Id: loginSource, Kind: "ldap"}} {
			if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Kind: source.Kind, Name: "账号范围回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
				return err
			}
		}
		if err := insertGuardHREmployee(ctx, tx, hrSource, guardHREmployee{externalID: "hr-inside", email: "inside@example.invalid", phone: "13800000001", primaryDept: inside, departments: map[string]int64{"ext-inside": inside, "ext-outside": outside}}); err != nil {
			return err
		}
		if err := insertGuardHREmployee(ctx, tx, hrSource, guardHREmployee{externalID: "hr-outside", email: "outside@example.invalid", phone: "13800000002", primaryDept: outside, departments: map[string]int64{"ext-outside": outside}}); err != nil {
			return err
		}
		items, total, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: hrSource})
		if err != nil {
			return err
		}
		if total != 1 || len(items) != 1 || items[0].ExternalId != "hr-inside" {
			return fmt.Errorf("only employees inside the data scope may be listed, got total=%d items=%+v", total, items)
		}
		if items[0].Email != "" || items[0].Phone != "13800000001" || !reflect.DeepEqual(items[0].DepartmentIDs, []string{"ext-inside"}) {
			return fmt.Errorf("hidden fields and out-of-scope departments must be removed, got %+v", items[0])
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
		items, total, err = IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: loginSource})
		if err != nil {
			return err
		}
		listed := map[string]bool{}
		for _, item := range items {
			listed[item.ExternalId] = true
		}
		if total != 2 || !listed["unbound"] || !listed["bound-inside"] || listed["bound-outside"] {
			return fmt.Errorf("bindings to accounts outside the data scope must not be listed, got total=%d listed=%v", total, listed)
		}
		return nil
	})
}

// 企业密码登录只有目录明确判定凭据错误才计入失败锁定：锁定期间被拒绝的尝试不再续上锁，
// 目录不可用时提示不可用、只留不计数的记录，输对密码的人不会因故障被锁。
func TestIdentityPasswordLoginCountsOnlyCredentialFailuresPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		ip := fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)
		ctx = bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip})
		sourceID, err := insertGuardLDAPSource(ctx, tx)
		if err != nil {
			return err
		}
		countLogs := func(username, msg string) (int, error) {
			return dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{TenantId: consts.DefaultTenantId, Username: username, Ip: ip, Status: 2, Msg: msg}).Count()
		}
		username := fmt.Sprintf("ldap_lock_%d", id)
		for attempt := 0; attempt < 5; attempt++ {
			if _, err := IdentitySource().PasswordLogin(ctx, sourceID, username, ""); err == nil || !strings.Contains(err.Error(), "企业账号验证失败") {
				return fmt.Errorf("attempt %d must fail as a credential error, got %v", attempt, err)
			}
		}
		if _, err := IdentitySource().PasswordLogin(ctx, sourceID, username, ""); err == nil || !strings.Contains(err.Error(), "登录失败次数过多") {
			return fmt.Errorf("the sixth attempt must be rejected by the failure lock, got %v", err)
		}
		if failures, err := countLogs(username, systemauditlog.IdentityLoginFailureKey); err != nil || failures != 5 {
			return fmt.Errorf("attempts rejected by the lock must not extend it, want 5 counted failures, got %d (%v)", failures, err)
		}

		unreachable := fmt.Sprintf("ldap_down_%d", id)
		if _, err := IdentitySource().PasswordLogin(ctx, sourceID, unreachable, "Correct-9274!"); err == nil || !strings.Contains(err.Error(), "暂时不可用") {
			return fmt.Errorf("an unreachable directory must be reported as unavailable, got %v", err)
		}
		if failures, err := countLogs(unreachable, systemauditlog.IdentityLoginFailureKey); err != nil || failures != 0 {
			return fmt.Errorf("directory outages must not count toward the failure lock, got %d (%v)", failures, err)
		}
		if outages, err := countLogs(unreachable, identityUnavailableKey); err != nil || outages != 1 {
			return fmt.Errorf("directory outages must still be recorded, got %d (%v)", outages, err)
		}
		return nil
	})
}

// 企业登录账号列表里的外部用户名、显示名就是账号的用户名、姓名：按操作人对账号用户名、姓名字段的权限输出，
// 看不到的列置空，也不参与关键字搜索，否则逐字试探就能还原隐藏的姓名。登录源和人事源同样处理。
func TestIdentityAccountNamesFollowFieldPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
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
		hrSource, loginSource := snowflake.GenID(), snowflake.GenID()
		for _, source := range []entity.AdminIdentitySource{{Id: hrSource, Kind: "moka"}, {Id: loginSource, Kind: "ldap"}} {
			if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Kind: source.Kind, Name: "账号字段回归", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
				return err
			}
		}
		if err := insertGuardHREmployee(ctx, tx, hrSource, guardHREmployee{externalID: "hr.visible"}); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: snowflake.GenID(), TenantId: tenant, SourceId: loginSource,
			ExternalId: "login-named", Username: "login.visible", DisplayName: "人事员工", Status: "active"}).Insert()); err != nil {
			return err
		}
		for _, source := range []struct {
			id       int64
			username string
		}{{hrSource, "hr.visible"}, {loginSource, "login.visible"}} {
			items, _, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: source.id})
			if err != nil {
				return err
			}
			if len(items) != 1 || items[0].DisplayName != "" || items[0].Username != source.username {
				return fmt.Errorf("a hidden real name must be blanked while the visible username stays, got %+v", items)
			}
			if _, total, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: source.id, Keyword: "人事"}); err != nil || total != 0 {
				return fmt.Errorf("searching by a hidden real name must match nothing, got total=%d err=%v", total, err)
			}
			if _, total, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: source.id, Keyword: source.username}); err != nil || total != 1 {
				return fmt.Errorf("searching by a visible username must still work, got total=%d err=%v", total, err)
			}
		}
		// 用户名也隐藏时两列都置空，关键字搜索不再命中任何行。
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.realName:hidden", "system:user.username:hidden"); err != nil {
			return err
		}
		items, _, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: loginSource})
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].Username != "" || items[0].DisplayName != "" {
			return fmt.Errorf("a hidden username must be blanked, got %+v", items)
		}
		if _, total, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: loginSource, Keyword: "login"}); err != nil || total != 0 {
			return fmt.Errorf("searching by a hidden username must match nothing, got total=%d err=%v", total, err)
		}
		return nil
	})
}
