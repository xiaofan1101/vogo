package identity

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestIdentityDirectoryGrantsAndRevocationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Name: "目录", Kind: "ldap", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: source.Name, Kind: source.Kind, Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "company", Name: "总部"}, {ID: "team", Name: "研发", ParentID: "company"}}, Users: []directory.User{{ID: "stable-user", Username: f.Username, Name: "目录用户", Active: true, DepartmentIDs: []string{"team"}, Groups: []string{"employees"}}}}
		departments, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
		if err != nil {
			return err
		}
		mapping := model.IdentityMapping{ID: snowflake.GenID(), ExternalGroup: "employees", RoleId: f.Role}
		if err = pgmodel.RequireOne(dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: mapping.ID, TenantId: tenant, SourceId: source.Id, RoleId: f.Role, ExternalGroup: "employees"}).Insert()); err != nil {
			return err
		}
		cfg := directory.Config{AllowedGroups: []string{"employees"}}
		plan, _, _ := buildIdentityPlan(snap, nil, nil, cfg)
		if err = annotateIdentityPlanTx(ctx, tx, snap, nil, true, []model.IdentityMapping{mapping}, plan); err != nil {
			return err
		}
		if plan[0].Action != "conflict" {
			return fmt.Errorf("preview did not expose local username conflict")
		}
		// A same-name account is a conflict, never an automatic takeover.
		id, err := applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], departments, []model.IdentityMapping{mapping}, true)
		if err != nil {
			return err
		}
		if id != 0 {
			return fmt.Errorf("same-name account was auto-bound")
		}
		var identity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id}).Fields("id,source_id,user_id,status").Scan(&identity); err != nil {
			return err
		}
		if identity.Status != "conflict" {
			return fmt.Errorf("missing conflict state")
		}
		if err = IdentitySource().Bind(ctx, identity.Id, f.User); err != nil {
			return err
		}
		id, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], departments, []model.IdentityMapping{mapping}, true)
		if err != nil {
			return err
		}
		if id != f.User {
			return fmt.Errorf("binding changed local ID")
		}
		builtin, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant}).Where("is_builtin", true).Fields("id").Value()
		if err != nil {
			return err
		}
		if builtin.Int64() == 0 {
			return fmt.Errorf("fixture needs a built-in role")
		}
		if err = systemguard.EnsureDirectoryRolesTx(ctx, tx, tenant, f.User, []int64{builtin.Int64()}); err == nil {
			return fmt.Errorf("post-binding role assignment can turn directory user into built-in administrator")
		}
		if err = systemguard.EnsureDirectoryRolesTx(ctx, tx, tenant, f.User, []int64{f.Role}); err != nil {
			return err
		}
		if err = systemguard.EnsureDirectoryRolesTx(ctx, tx, tenant, f.Actor, []int64{builtin.Int64()}); err != nil {
			return err
		}
		if err = systemguard.EnsureDirectoryProfileTx(ctx, tx, tenant, f.User, "changed locally", snap.Users[0].Email, snap.Users[0].Phone, nil); err == nil {
			return fmt.Errorf("ordinary profile endpoint can overwrite directory attributes")
		}
		if err = systemguard.EnsureDirectoryProfileTx(ctx, tx, tenant, f.User, snap.Users[0].Name, snap.Users[0].Email, snap.Users[0].Phone, nil); err != nil {
			return err
		}
		if err = systemsession.ValidateAdminIdentityTx(ctx, tx, tenant, f.User, source.Id); err != nil {
			return err
		}
		roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenant, f.User)
		if err != nil {
			return err
		}
		if len(roles) != 2 {
			return fmt.Errorf("effective roles duplicated manual grant: %v", roles)
		}
		// Cross-tenant identities cannot satisfy an otherwise identical source/user lookup.
		if systemsession.ValidateAdminIdentityTx(ctx, tx, "other-tenant", f.User, source.Id) == nil {
			return fmt.Errorf("cross-tenant identity accepted")
		}
		if err = systemguard.EnsureLocalCredentialTx(ctx, tx, tenant, f.User); err == nil {
			return fmt.Errorf("directory account gained a local password path")
		}
		if err = IdentitySource().Revoke(ctx, identity.Id); err != nil {
			return err
		}
		if systemsession.ValidateAdminIdentityTx(ctx, tx, tenant, f.User, source.Id) == nil {
			return fmt.Errorf("revoked identity remained active")
		}
		roles, err = systemaccess.RoleIdsForUserTx(ctx, tx, tenant, f.User)
		if err != nil {
			return err
		}
		if len(roles) != 2 {
			return fmt.Errorf("manual grants lost during directory revocation")
		}
		id, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], departments, []model.IdentityMapping{mapping}, true)
		if err != nil {
			return err
		}
		if id != 0 {
			return fmt.Errorf("sync resurrected a revoked identity")
		}
		return nil
	})
}

func TestIdentitySyncApplyVersionAndLocalAccountCreationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID, runID := snowflake.GenID(), snowflake.GenID()
		cfg := directory.Config{Kind: "ldap", Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}, AllowedGroups: []string{"dept:team"}}
		settings, err := identityJSON(ctx, tenant, sourceID, IdentityConfigPurpose, cfg)
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "同步验收", Kind: "ldap", Status: 1, Version: 1, AutoCreate: true, Settings: settings}).Insert()); err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{Id: snowflake.GenID(), TenantId: tenant, SourceId: sourceID, RoleId: f.Role, ExternalGroup: "dept:team"}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "team", Name: "研发部"}}, Users: []directory.User{{ID: "employee", Username: f.Username + "_new", Name: "员工", Email: "employee@example.invalid", Active: true, DepartmentIDs: []string{"team"}}}}
		payload, err := identityJSON(ctx, tenant, runID, IdentitySnapshotPurpose, snap)
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: runID, TenantId: tenant, SourceId: sourceID, SourceVersion: 1, Mode: "preview", Status: "ready", Snapshot: payload}).Insert()); err != nil {
			return err
		}
		if err = applyIdentityRunTx(ctx, tx, runID, true); err == nil {
			return fmt.Errorf("first synchronization applied without review")
		}
		if err = applyIdentityRunTx(ctx, tx, runID, false); err != nil {
			return err
		}
		var user entity.AdminUser
		if err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Username: snap.Users[0].Username}).Fields("id,identity_source_id,local_login_enabled,password,dept_id,email").Scan(&user); err != nil {
			return err
		}
		if user.Id == 0 || user.IdentitySourceId != sourceID || user.LocalLoginEnabled || user.Password != "" || user.DeptId == 0 {
			return fmt.Errorf("directory account creation violated ownership")
		}
		if err = applyIdentityRunTx(ctx, tx, runID, false); err == nil {
			return fmt.Errorf("applied preview was replayed")
		}
		source, err := sourceTx(ctx, tx, sourceID, false)
		if err != nil {
			return err
		}
		_, orgs, err := identityRowsTx(ctx, tx, source)
		if err != nil {
			return err
		}
		mapping := map[string]int64{}
		for _, org := range orgs {
			mapping[org.ExternalId] = org.DeptId
		}
		roles, err := sourceMappingsTx(ctx, tx, sourceID)
		if err != nil {
			return err
		}
		before, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, user.Id)
		if err != nil {
			return err
		}
		profile := snap.Users[0]
		profile.Email = ""
		profile.ProfileFields = map[string]bool{"name": true}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, profile, mapping, roles, true); err != nil {
			return err
		}
		email, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: user.Id}).Fields("email").Value()
		if err != nil {
			return err
		}
		if email.String() != user.Email {
			return fmt.Errorf("unreadable upstream email cleared stored profile")
		}
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, profile, mapping, nil, true); err != nil {
			return err
		}
		after, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, user.Id)
		if err != nil {
			return err
		}
		if after <= before {
			return fmt.Errorf("directory role removal did not invalidate sessions")
		}
		return nil
	})
}

func TestIdentityOAuthTicketIsBrowserTenantBoundAndOneUsePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		state, _ := identityNonce()
		browser, _ := identityNonce()
		other, _ := identityNonce()
		id := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: id, TenantId: bizctx.TenantID(ctx), SourceId: 42, SourceVersion: 7, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(time.Minute))}).Insert()); err != nil {
			return err
		}
		if _, err := consumeIdentityTicketTx(ctx, tx, state, other); err == nil {
			return fmt.Errorf("different browser consumed OAuth ticket")
		}
		if _, err := consumeIdentityTicketTx(bizctx.WithValues(ctx, bizctx.Values{TenantID: "other"}), tx, state, browser); err == nil {
			return fmt.Errorf("different tenant consumed OAuth ticket")
		}
		ticket, err := consumeIdentityTicketTx(ctx, tx, state, browser)
		if err != nil {
			return err
		}
		if ticket.SourceId != 42 || ticket.SourceVersion != 7 {
			return fmt.Errorf("ticket authority lost")
		}
		if _, err := consumeIdentityTicketTx(ctx, tx, state, browser); err == nil {
			return fmt.Errorf("OAuth ticket replay accepted")
		}
		if err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: id, TenantId: bizctx.TenantID(ctx), SourceId: 42, SourceVersion: 7, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(-time.Minute))}).Insert()); err != nil {
			return err
		}
		if _, err := consumeIdentityTicketTx(ctx, tx, state, browser); err == nil {
			return fmt.Errorf("expired OAuth ticket accepted")
		}
		return nil
	})
}
func TestIdentityExpiryVersionAndDepartmentMovePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Name: "组织", Kind: "ldap", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: source.Name, Kind: source.Kind, Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C", ParentID: "a"}}}
		ids, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
		if err != nil {
			return err
		}
		_, orgs, err := identityRowsTx(ctx, tx, source)
		if err != nil {
			return err
		}
		snap.Departments[2].ParentID = "b"
		moved, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, orgs)
		if err != nil {
			return err
		}
		if ids["c"] != moved["c"] {
			return fmt.Errorf("organization move created a new department")
		}
		parent, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: moved["c"]}).Fields("pid").Value()
		if err != nil {
			return err
		}
		if parent.Int64() != ids["b"] {
			return fmt.Errorf("organization move not applied")
		}
		if systemorg.EnsureManualDeptTx(ctx, tx, tenant, ids["c"]) == nil {
			return fmt.Errorf("directory department can be manually edited")
		}
		identity := snowflake.GenID()
		if err = pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: identity, TenantId: tenant, SourceId: source.Id, UserId: f.User, ExternalId: "expiry", Username: f.Username, Status: "active", SourceVersion: 1, ValidUntil: gtime.New(time.Now().Add(time.Minute))}).Insert()); err != nil {
			return err
		}
		if err = systemsession.ValidateAdminIdentityTx(ctx, tx, tenant, f.User, source.Id); err != nil {
			return err
		}
		if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{Version: 2}).Update(); err != nil {
			return err
		}
		if systemsession.ValidateAdminIdentityTx(ctx, tx, tenant, f.User, source.Id) == nil {
			return fmt.Errorf("stale configuration identity accepted")
		}
		if _, err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: identity}).Data(do.AdminExternalIdentity{SourceVersion: 2, ValidUntil: gtime.New(time.Now().Add(-time.Minute))}).Update(); err != nil {
			return err
		}
		if systemsession.ValidateAdminIdentityTx(ctx, tx, tenant, f.User, source.Id) == nil {
			return fmt.Errorf("expired identity accepted")
		}
		return nil
	})
}
