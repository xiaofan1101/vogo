package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	api "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/system/credential"
	"vogo/internal/service/system/guard"
	"vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestManualIdentityChangeProtectionPostgres(t *testing.T) {
	const tenant = consts.DefaultTenantId
	const password = "Own-Login-3859!"
	for _, tc := range []struct {
		name              string
		disable, retained bool
	}{
		{"disable-mixed", true, false}, {"disable-retained", true, true},
		{"revoke-last", false, false}, {"revoke-retained", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				// 外层夹具回滚，不释放实际投递钩子。每次调用用保存点模拟独立请求。
				ctx, _ = tenancy.WithAfterCommitHooks(ctx)
				ctx = bizctx.WithValues(ctx, bizctx.Values{Username: "operator", ClientIP: fmt.Sprintf("192.0.2.%d", snowflake.GenID()%250)})
				hash, err := credential.HashPassword(password)
				if err != nil {
					return err
				}
				if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Data(do.AdminUser{Password: hash}).Update(); err != nil {
					return err
				}
				fixture := manualIdentityFixture{source: snowflake.GenID()}
				if err = fixture.seed(ctx, tx, tc.retained); err != nil {
					return err
				}

				apply := func(pass string) error {
					return tx.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
						if tc.disable {
							_, err := IdentitySource.Status(ctx, &api.IdentityStatusReq{Id: fixture.source, Version: 1, Status: consts.StatusDisabled, OperatorPassword: pass})
							return err
						}
						_, err := IdentitySource.Revoke(ctx, &api.IdentityRevokeReq{Id: fixture.accounts[0].identity, OperatorPassword: pass})
						return err
					})
				}
				check := func(applied bool) error {
					for i, account := range fixture.accounts {
						if err := account.check(ctx, tx, applied && (tc.disable || i == 0)); err != nil {
							return err
						}
					}
					return nil
				}
				pass := ""
				if !tc.retained {
					if err = apply(""); gerror.Code(err).Code() != consts.CodeStepUpRequired {
						return fmt.Errorf("expected password challenge, got %v", err)
					}
					if err = check(false); err != nil {
						return err
					}
					if err = apply("incorrect"); gerror.Code(err).Code() != consts.CodePasswordWrong {
						return fmt.Errorf("expected password rejection, got %v", err)
					}
					if err = check(false); err != nil {
						return err
					}
					pass = password
				}
				if err = apply(pass); err != nil {
					return err
				}
				return check(true)
			})
		})
	}
}

type manualIdentityFixture struct {
	source   int64
	accounts [2]mappedAccount
}

type mappedAccount struct {
	user, identity, version int64
	retained                bool
}

func (fixture *manualIdentityFixture) seed(ctx context.Context, tx gdb.TX, retainedRole bool) error {
	const tenant = consts.DefaultTenantId
	source := fixture.source
	mapping := snowflake.GenID()
	mapped, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:resetPwd")
	if err != nil {
		return err
	}
	manual, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:lock")
	if err != nil {
		return err
	}
	if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{TenantId: tenant, Id: source, Name: "测试目录", Kind: "ldap", Status: 1, Version: 1}).Insert(); err != nil {
		return err
	}
	if _, err = dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Data(do.AdminIdentityMapping{TenantId: tenant, Id: mapping, SourceId: source, ExternalGroup: "staff", RoleId: mapped}).Insert(); err != nil {
		return err
	}

	// 第一个账号是操作目标。另一个账号始终保留手工角色，停用时同步失效，单独撤销时不受影响。

	for i, retained := range []bool{retainedRole, true} {
		var roles []int64
		if retained {
			roles = []int64{manual}
		}
		user, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, roles...)
		if err != nil {
			return err
		}
		ext := snowflake.GenID()

		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: user}).Data(do.AdminUser{IdentitySourceId: source, LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		if _, err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{
			TenantId: tenant, Id: ext, SourceId: source, ExternalId: fmt.Sprint(user), UserId: user, Username: fmt.Sprintf("grant_effect_%d", user),
			Status: "active", SourceVersion: 1, ValidUntil: bizfixture.HoursFromNow(1),
		}).Insert(); err != nil {
			return err
		}
		if _, err = dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Data(do.AdminIdentityRoleGrant{
			TenantId: tenant, Id: snowflake.GenID(), SourceId: source, IdentityId: ext, MappingId: mapping, UserId: user, RoleId: mapped,
		}).Insert(); err != nil {
			return err
		}
		before, err := session.EnsureAdminSessionVersionTx(ctx, tx, tenant, user)
		if err != nil {
			return err
		}
		fixture.accounts[i] = mappedAccount{user: user, identity: ext, version: before, retained: retained}
	}
	return nil
}

func (a mappedAccount) check(ctx context.Context, tx gdb.TX, changed bool) error {
	const tenant = consts.DefaultTenantId
	grants := 1
	if changed {
		grants = 0
	}
	if n, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, IdentityId: a.identity, UserId: a.user}).Count(); err != nil || n != grants {
		return fmt.Errorf("user %d has %d directory grants, want %d: %v", a.user, n, grants, err)
	}
	v, err := session.EnsureAdminSessionVersionTx(ctx, tx, tenant, a.user)
	if err != nil || (v != a.version) != changed {
		return fmt.Errorf("user %d session %d -> %d, want change=%t: %v", a.user, a.version, v, changed, err)
	}
	privileged := !changed || a.retained
	if admin, err := guard.IsPrivilegedAccountTx(ctx, tx, tenant, a.user); err != nil || admin != privileged {
		return fmt.Errorf("user %d privileged=%t, want %t: %v", a.user, admin, privileged, err)
	}
	notices := 0
	if !privileged {
		notices = 1
	}
	if n, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: a.user}).Count(); err != nil || n != notices {
		return fmt.Errorf("user %d got %d notices, want %d: %v", a.user, n, notices, err)
	}
	return nil
}
