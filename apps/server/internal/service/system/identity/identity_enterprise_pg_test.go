package identity

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func TestIdentityHREmployeesCannotAlterBackendAccountsPostgres(t *testing.T) {
	for _, kind := range []string{"moka", "beisen"} {
		t.Run(kind, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				tenant := bizctx.TenantID(ctx)
				source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Name: "人事", Kind: kind, Status: 1, Version: 1}
				cfg := directory.Config{Kind: kind}
				settings, err := identityJSON(ctx, tenant, source.Id, IdentityConfigPurpose, cfg)
				if err != nil {
					return err
				}
				if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: source.Name, Kind: kind, Status: 1, Version: 1, Settings: settings}).Insert()); err != nil {
					return err
				}
				before, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("id,username,real_name,email,phone,identity_source_id,local_login_enabled,dept_id").One()
				if err != nil {
					return err
				}
				beforeSession, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
				if err != nil {
					return err
				}
				beforeRoles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenant, f.User)
				if err != nil {
					return err
				}
				snap := directory.Snapshot{Departments: []directory.Department{{ID: "root", Name: "总部"}, {ID: "team", Name: "历史部门", ParentID: "root", Disabled: true}}, Users: []directory.User{{ID: "employee", Username: f.Username, Name: "人事姓名", Email: "employee@example.invalid", Phone: "123456", Active: true, DepartmentIDs: []string{"team"}}}}
				orgs, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil)
				if err != nil {
					return err
				}
				// Even a caller supplying auto-create and a role cannot grant HR records login authority.
				id, err := applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], orgs, []model.IdentityMapping{{ExternalGroup: "dept:team", RoleId: f.Role}}, true)
				if err != nil || id != 0 {
					return fmt.Errorf("HR created an account: %d %v", id, err)
				}
				var employee entity.AdminExternalIdentity
				if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id, ExternalId: "employee"}).Fields("id,external_id,user_id,status,snapshot").Scan(&employee); err != nil {
					return err
				}
				if employee.UserId != 0 || strings.Contains(employee.Snapshot.String(), snap.Users[0].Email) {
					return fmt.Errorf("HR binding or plaintext profile persisted")
				}
				items, total, err := IdentitySource().Accounts(ctx, model.IdentityQuery{SourceId: source.Id})
				if err != nil || total != 1 || len(items) != 1 || items[0].Email != snap.Users[0].Email || len(items[0].DepartmentIDs) != 1 {
					return fmt.Errorf("HR profile unreadable: %v", err)
				}
				otherCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: "other-tenant"})
				if employeeFields(otherCtx, employee, &model.IdentityAccount{}) == nil {
					return fmt.Errorf("cross-tenant profile decryption allowed")
				}
				if IdentitySource().Bind(ctx, employee.Id, f.User) == nil {
					return fmt.Errorf("HR account bind allowed")
				}
				if IdentitySource().Revoke(ctx, employee.Id) == nil {
					return fmt.Errorf("HR login revoke allowed")
				}
				snap.Users[0].Active = false
				if _, err = applyIdentityUserTx(ctx, tx, source, cfg, snap.Users[0], orgs, nil, false); err != nil {
					return err
				}
				status, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: employee.Id}).Fields("status").Value()
				if err != nil || status.String() != "disabled" {
					return fmt.Errorf("departure not synchronized: %v", err)
				}
				deptStatus, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: orgs["team"]}).Fields("status").Value()
				if err != nil || deptStatus.Int() != 2 {
					return fmt.Errorf("disabled department not synchronized: %v", err)
				}
				after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("id,username,real_name,email,phone,identity_source_id,local_login_enabled,dept_id").One()
				if err != nil {
					return err
				}
				afterSession, err := systemsession.EnsureSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
				if err != nil {
					return err
				}
				afterRoles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenant, f.User)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(before.Map(), after.Map()) || beforeSession != afterSession || !batchids.SameSet(beforeRoles, afterRoles) {
					return fmt.Errorf("HR import changed existing account/profile/session/roles")
				}
				count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, IdentitySourceId: source.Id}).Count()
				if err != nil || count != 0 {
					return fmt.Errorf("HR import created backend account: %v", err)
				}
				return nil
			})
		})
	}
}

func TestIdentityAutoCreationRequiresMatchedRolePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Name: "Okta", Kind: "okta", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: source.Name, Kind: source.Kind, Status: 1, Version: 1}).Insert()); err != nil {
			return err
		}
		u := directory.User{ID: "stable", Username: f.Username + "_new", Name: "员工", Active: true, Groups: []string{"allowed"}}
		cfg := directory.Config{Kind: "okta", AllowedGroups: []string{"allowed"}}
		mappings := []model.IdentityMapping{{ID: snowflake.GenID(), ExternalGroup: "other", RoleId: f.Role}}
		plan, _, _ := buildIdentityPlan(directory.Snapshot{Users: []directory.User{u}}, nil, nil, cfg)
		if err := annotateIdentityPlanTx(ctx, tx, directory.Snapshot{Users: []directory.User{u}}, nil, true, mappings, plan); err != nil {
			return err
		}
		if reason := plan[0].storedReason(); reason.Key != "identity.reason_no_role_mapping" {
			return fmt.Errorf("preview promises unauthorized account creation")
		}
		id, err := applyIdentityUserTx(ctx, tx, source, cfg, u, nil, mappings, true)
		if err != nil || id != 0 {
			return fmt.Errorf("unmatched roles created account: %v", err)
		}
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Username: u.Username}).Count()
		if err != nil || count != 0 {
			return fmt.Errorf("unmatched user persisted: %v", err)
		}
		return nil
	})
}

func TestIdentityHRSourceSettingsAndPublicLoginPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:8888"})
		in := model.IdentitySourceInput{Name: "北森", Kind: "beisen", Status: 1, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: directory.Config{AppID: "app-key", Secret: "secret-value", DirectorySecret: "second-secret", RootIDs: []string{"100"}}}
		in.Config.Organization = &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}
		id, err := IdentitySource().Save(ctx, in)
		if err != nil {
			return err
		}
		out, err := IdentitySource().Detail(ctx, id)
		if err != nil {
			return err
		}
		if !out.HasSecret || !out.HasDirectorySecret || out.Config.Secret != "" || out.Config.DirectorySecret != "" {
			return fmt.Errorf("identity secrets disclosed")
		}
		out.Name = "北森更新"
		if _, err = IdentitySource().Save(ctx, out.IdentitySourceInput); err != nil {
			return err
		}
		source, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err := sourceConfig(ctx, source)
		if err != nil {
			return err
		}
		if cfg.Secret != "secret-value" || cfg.DirectorySecret != "second-secret" {
			return fmt.Errorf("blank edit cleared secrets")
		}
		providers, err := IdentitySource().Providers(ctx)
		if err != nil {
			return err
		}
		for _, provider := range providers {
			if provider.ID == id {
				return fmt.Errorf("HR exposed on login page")
			}
		}
		if _, _, _, err = publicIdentitySource(ctx, id); err == nil {
			return fmt.Errorf("HR direct authorize endpoint available")
		}
		out.Version = source.Version
		out.AutoCreate = true
		out.Config.AllowedGroups = []string{"staff"}
		out.Mappings = []model.IdentityMapping{{ExternalGroup: "staff", RoleId: f.Role}}
		if _, err = IdentitySource().Save(ctx, out.IdentitySourceInput); err == nil {
			return fmt.Errorf("HR privilege settings accepted")
		}
		// Failed configuration must leave the source version and original settings intact.
		current, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if current.Version != source.Version {
			return fmt.Errorf("failed save persisted")
		}
		// Tenant-bound Accounts must never expose another tenant's employee profiles.
		other := bizctx.WithValues(ctx, bizctx.Values{TenantID: "other-tenant"})
		if _, err = sourceTx(other, tx, id, false); err == nil {
			return fmt.Errorf("cross-tenant source readable")
		}
		// Identity authority is immutable once any employee identity exists.
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, directory.User{ID: "stable", Username: "hr_employee", Name: "员工", Active: true}, nil, nil, false); err != nil {
			return err
		}
		out.AutoCreate = false
		out.Config.AllowedGroups = nil
		out.Mappings = nil
		out.Config.AppID = "other-company"
		if _, err = IdentitySource().Save(ctx, out.IdentitySourceInput); err == nil {
			return fmt.Errorf("HR directory authority replaced under existing records")
		}
		// Existing rows remain meaningful history even when removed from the next complete import.
		runID := snowflake.GenID()
		payload, err := identityJSON(ctx, bizctx.TenantID(ctx), runID, IdentitySnapshotPurpose, directory.Snapshot{})
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: runID, TenantId: bizctx.TenantID(ctx), SourceId: id, SourceVersion: source.Version, Mode: "preview", Status: "ready", CreatedAt: gtime.Now(), Snapshot: payload}).Insert()); err != nil {
			return err
		}
		if err = applyIdentityRunTx(ctx, tx, runID, false); err != nil {
			return err
		}
		status, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: bizctx.TenantID(ctx), SourceId: id, ExternalId: "stable"}).Fields("status").Value()
		if err != nil || status.String() != "missing" {
			return fmt.Errorf("missing HR identity not retained: %v", err)
		}
		return nil
	})
}
