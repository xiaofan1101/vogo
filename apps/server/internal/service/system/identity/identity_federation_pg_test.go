package identity

import (
	"context"
	"fmt"
	"strings"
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
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestIdentityFederationPreservesDepartmentAndBoundsSessionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Name: "SSO", Kind: "oidc", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: source.Name, Kind: source.Kind, Status: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if _, err := enqueueIdentitySyncTx(ctx, tx, source, "preview"); err == nil {
			return fmt.Errorf("login-only source accepted directory sync")
		}
		deptID := snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: deptID, TenantId: tenant, Name: "Local team", Pid: 0, Level: 1, TreePath: "0/", Status: 1}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{DeptId: deptID}).Update()); err != nil {
			return err
		}
		before, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("dept_id").Value()
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{IdentitySourceId: source.Id, LocalLoginEnabled: false}).Update()); err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: snowflake.GenID(), TenantId: tenant, SourceId: source.Id, ExternalId: "stable", Username: f.Username, UserId: f.User, Status: "active"}).Insert()); err != nil {
			return err
		}
		deadline := time.Now().Add(90 * time.Second).Unix()
		u := directory.User{ID: "stable", Username: f.Username, Active: true, ProfileFields: map[string]bool{}, SessionNotOnOrAfter: deadline}
		if _, err = applyIdentityUserTx(ctx, tx, source, directory.Config{Kind: "oidc"}, u, nil, nil, false); err != nil {
			return err
		}
		after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Fields("dept_id").Value()
		if err != nil {
			return err
		}
		if after.Int64() != before.Int64() {
			return fmt.Errorf("SSO changed the local department")
		}
		var identity entity.AdminExternalIdentity
		if err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id, UserId: f.User}).Fields("valid_until").Scan(&identity); err != nil {
			return err
		}
		if identity.ValidUntil.Timestamp() > deadline {
			return fmt.Errorf("local login outlived the asserted session")
		}
		return nil
	})
}

func TestIdentitySAMLStagedResultRequiresSameBrowserAndIsOneUsePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		state, _ := identityNonce()
		browser, _ := identityNonce()
		other, _ := identityNonce()
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "saml", Status: 1, Version: 1}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Name: "SAML", Kind: "saml", Status: 1, Version: 1}).Insert()); err != nil {
			return err
		}
		ticket := entity.AdminIdentityTicket{Id: snowflake.GenID(), TenantId: tenant, SourceId: source.Id, SourceVersion: 1}
		if err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: ticket.Id, TenantId: tenant, SourceId: source.Id, SourceVersion: 1, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(time.Minute))}).Insert()); err != nil {
			return err
		}
		user := directory.User{ID: "subject-private", Username: "sam-user", Active: true}
		if err := stageIdentitySAMLTx(ctx, tx, source, ticket, user, time.Now().Add(time.Minute)); err != nil {
			return err
		}
		if err := stageIdentitySAMLTx(ctx, tx, source, ticket, user, time.Now().Add(time.Minute)); err == nil {
			return fmt.Errorf("assertion replay replaced staged result")
		}
		if _, err := consumeIdentityTicketTx(ctx, tx, state, other); err == nil {
			return fmt.Errorf("foreign browser consumed SAML result")
		}
		ticket, err := consumeIdentityTicketTx(ctx, tx, state, browser)
		if err != nil {
			return err
		}
		if ticket.Payload == nil || strings.Contains(ticket.Payload.String(), user.ID) {
			return fmt.Errorf("staged result was not encrypted")
		}
		got, err := identitySAMLUser(ctx, ticket)
		if err != nil || got.ID != user.ID {
			return fmt.Errorf("valid staged result failed: %v", err)
		}
		swapped := ticket
		swapped.TenantId = "other"
		if _, err = identitySAMLUser(ctx, swapped); err == nil {
			return fmt.Errorf("cross-tenant payload decryption accepted")
		}
		swapped = ticket
		swapped.Id++
		if _, err = identitySAMLUser(ctx, swapped); err == nil {
			return fmt.Errorf("cross-ticket payload decryption accepted")
		}
		if _, err = consumeIdentityTicketTx(ctx, tx, state, browser); err == nil {
			return fmt.Errorf("SAML result consumed twice")
		}
		return nil
	})
}

func TestIdentityFederationSettingsAndProvisioningPostgres(t *testing.T) {
	// 回调地址只认部署配置的前端地址或租户登记的域名，不看请求 Host。
	t.Setenv("VOGO_CORS_ALLOWED_ORIGINS", "http://localhost:8888")
	for _, kind := range []string{"oauth2", "oidc", "saml"} {
		t.Run(kind, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:8888"})
				tenant := bizctx.TenantID(ctx)
				cfg := directory.Config{Kind: kind, AppID: "app", Secret: "secret", IssuerURL: "https://id.example", RedirectURL: "http://localhost:8888/admin/auth/identity-callback", AllowedGroups: []string{"staff"}, Federation: &directory.FederationConfig{AuthorizationURL: "https://id.example/authorize", TokenURL: "https://id.example/token", UserInfoURL: "https://id.example/me", Fields: directory.ClaimMapping{Subject: "/id", Groups: "/groups"}}}
				if kind == "oidc" {
					cfg.Federation.Fields.Subject = "/sub"
				}
				if kind == "saml" {
					cfg.AppID = ""
					cfg.Secret = ""
					cfg.Federation.Fields = directory.ClaimMapping{Groups: "groups"}
					idp := directory.Config{Kind: "saml", Federation: &directory.FederationConfig{}}
					if err := directory.PrepareSAML(&idp); err != nil {
						return err
					}
					cfg.Federation.SAML = directory.SAMLConfig{ACSURL: "http://localhost:8888" + directory.SAMLACSPath, SSOURL: "https://id.example/sso", IDPCert: idp.Federation.SAML.Certificate}
				}
				in := model.IdentitySourceInput{Name: "Generic login", Kind: kind, Status: 1, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: cfg, AutoCreate: true}
				if _, err := IdentitySource().Save(ctx, in); err == nil {
					return fmt.Errorf("automatic creation without role mapping allowed")
				}
				in.Mappings = []model.IdentityMapping{{ExternalGroup: "staff", RoleId: f.Role}}
				id, err := IdentitySource().Save(ctx, in)
				if err != nil {
					return err
				}
				out, err := IdentitySource().Detail(ctx, id)
				if err != nil {
					return err
				}
				if out.Config.Secret != "" || !out.HasSecret || out.Config.Federation == nil {
					return fmt.Errorf("config secrets or federation DTO invalid")
				}
				if kind == "saml" {
					xml, err := IdentitySource().Metadata(ctx, id)
					if err != nil {
						return err
					}
					if !strings.Contains(xml, out.Config.AppID) || strings.Contains(xml, "PRIVATE KEY") {
						return fmt.Errorf("invalid SP metadata")
					}
					if !strings.HasPrefix(out.Config.AppID, "urn:vogo:saml:") || out.Config.Federation.SAML.Certificate == "" {
						return fmt.Errorf("SP identity/certificate not generated")
					}
				}
				if _, err = IdentitySource().Save(ctx, out.IdentitySourceInput); err != nil {
					return err
				}
				source, err := sourceTx(ctx, tx, id, false)
				if err != nil {
					return err
				}
				saved, err := sourceConfig(ctx, source)
				if err != nil {
					return err
				}
				if saved.Secret == "" {
					return fmt.Errorf("blank edit lost stored key")
				}
				mappings, err := sourceMappingsTx(ctx, tx, id)
				if err != nil {
					return err
				}
				user := directory.User{ID: "new-subject", Username: fmt.Sprintf("sso_%d", id), Active: true, Groups: []string{"staff"}, ProfileFields: map[string]bool{}}
				localID, err := applyIdentityUserTx(ctx, tx, source, saved, user, nil, mappings, true)
				if err != nil || localID == 0 {
					return fmt.Errorf("mapped login did not provision: %v", err)
				}
				repeated, err := applyIdentityUserTx(ctx, tx, source, saved, user, nil, mappings, true)
				if err != nil || repeated != localID {
					return fmt.Errorf("repeat login changed local account: %v", err)
				}
				var account entity.AdminUser
				if err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: localID}).Fields("local_login_enabled,identity_source_id").Scan(&account); err != nil {
					return err
				}
				if account.LocalLoginEnabled || account.IdentitySourceId != id {
					return fmt.Errorf("SSO created local password fallback")
				}
				out.Version = source.Version
				out.Config.Federation.Fields.Subject = "different-subject"
				if _, err = IdentitySource().Save(ctx, out.IdentitySourceInput); err == nil {
					return fmt.Errorf("subject remapping could take over existing binding")
				}
				return nil
			})
		})
	}
}
