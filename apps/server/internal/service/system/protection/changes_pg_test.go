package protection_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/system/credential"
	"vogo/internal/service/system/guard"
	"vogo/internal/service/system/identity"
	"vogo/internal/service/system/menu"
	"vogo/internal/service/system/protection"
	"vogo/internal/service/system/role"
	"vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const (
	tenant           = consts.DefaultTenantId
	operatorPassword = "Own-Login-3859!"
	newPassword      = "Change-This-673!"
	resetCode        = "system:user:resetPwd"
)

// 外层夹具总是回滚，不释放它的投递钩子。每次业务调用用单独的保存点模拟请求事务。
func withOperator(t *testing.T, run func(context.Context, gdb.TX, bizfixture.Fixture) error) {
	t.Helper()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx, _ = tenancy.WithAfterCommitHooks(ctx)
		ctx = bizctx.WithValues(ctx, bizctx.Values{Username: "operator", ClientIP: fmt.Sprintf("192.0.2.%d", snowflake.GenID()%250)})
		hash, err := credential.HashPassword(operatorPassword)
		if err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Data(do.AdminUser{Password: hash}).Update(); err != nil {
			return err
		}
		return run(ctx, tx, f)
	})
}

func checkInbox(ctx context.Context, tx gdb.TX, id int64, want int) error {
	n, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: id}).Count()
	if err != nil {
		return err
	}
	if n != want {
		return fmt.Errorf("recipient %d got %d notices, want %d", id, n, want)
	}
	return nil
}

func TestResetPasswordProtectionPostgres(t *testing.T) {
	withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, resetCode)
		if err != nil {
			return err
		}
		admin, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, rid)
		if err != nil {
			return err
		}
		reset := func(pass string, ids ...int64) error { return user.User().ResetPassword(ctx, ids, newPassword, pass) }
		if err = reset("", f.User); err != nil {
			return err
		}
		if err = checkInbox(ctx, tx, f.User, 0); err != nil {
			return err
		}
		if err = reset("", f.User, admin); gerror.Code(err).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("mixed batch must require confirmation: %v", err)
		}
		if err = reset("incorrect", admin); gerror.Code(err).Code() != consts.CodePasswordWrong {
			return fmt.Errorf("expected wrong password: %v", err)
		}
		if err = checkInbox(ctx, tx, admin, 0); err != nil {
			return err
		}
		if err = reset(operatorPassword, f.User, admin); err != nil {
			return err
		}
		if err = checkInbox(ctx, tx, f.User, 0); err != nil {
			return err
		}
		if err = checkInbox(ctx, tx, admin, 1); err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.Actor}).Data(do.AdminUser{IdentitySourceId: 7, LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		if err = reset("", admin); err != nil {
			return err
		}
		return checkInbox(ctx, tx, admin, 2)
	})
}

func TestLossOfLastPrivilegeRequiresConfirmationPostgres(t *testing.T) {
	for _, op := range []string{"remove", "permission", "disable", "delete", "user", "menu", "menu-delete", "menu-edit"} {
		t.Run(op, func(t *testing.T) {
			withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, resetCode)
				if err != nil {
					return err
				}
				second, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, "system:user:lock")
				if err != nil {
					return err
				}
				id, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, rid)
				if err != nil {
					return err
				}
				other, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, rid, second)
				if err != nil {
					return err
				}
				mid, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant, RoleId: rid}).Fields("menu_id").Value()
				if err != nil {
					return err
				}
				code, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenant, Id: rid}).Fields("code").Value()
				if err != nil {
					return err
				}
				edit := func(ctx context.Context, menus ...int64) error {
					return role.Role().Edit(ctx, &model.RoleEditInput{Id: rid, Name: "权限回归", Code: code.String(), Status: 1, DataScope: 1, MenuIds: menus})
				}
				if op == "permission" {
					if err = edit(ctx, mid.Int64()); err != nil {
						return fmt.Errorf("rename: %w", err)
					}
				}
				apply := func(ctx context.Context) error {
					return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
						switch op {
						case "remove":
							return role.Role().RemoveMembers(ctx, rid, []int64{id, other})
						case "permission":
							return edit(ctx, []int64{}...)
						case "disable":
							return role.Role().SetStatus(ctx, []int64{rid}, consts.StatusDisabled)
						case "delete":
							return role.Role().Delete(ctx, []int64{rid})
						case "user":
							return user.User().Edit(ctx, &model.UserEditInput{Id: id, Username: fmt.Sprintf("grant_effect_%d", id), RealName: "授权影响", RoleIds: []int64{}, Status: 1})
						case "menu-delete":
							return menu.Menu().Delete(ctx, []int64{mid.Int64()})
						case "menu-edit":
							var button model.MenuEditInput
							if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Id: mid.Int64()}).Scan(&button); err != nil {
								return err
							}
							button.AuthCode = "system:user:testRead"
							return menu.Menu().Edit(ctx, &button)
						case "menu":
							return menu.Menu().SetStatus(ctx, []int64{mid.Int64()}, consts.StatusDisabled)
						default:
							panic(op)
						}
					})
				}
				if err = apply(ctx); gerror.Code(err).Code() != consts.CodeStepUpRequired {
					return fmt.Errorf("%s must challenge: %v", op, err)
				}
				if ok, e := guard.IsPrivilegedAccountTx(ctx, tx, tenant, id); e != nil || !ok {
					return fmt.Errorf("challenge failed to roll back: %v", e)
				}
				if err = checkInbox(ctx, tx, id, 0); err != nil {
					return err
				}
				verified, err := protection.Confirm(ctx, operatorPassword)
				if err != nil {
					return err
				}
				if err = apply(verified); err != nil {
					return err
				}
				if ok, e := guard.IsPrivilegedAccountTx(ctx, tx, tenant, id); e != nil || ok {
					return fmt.Errorf("still privileged: %v", e)
				}
				if err = checkInbox(ctx, tx, other, 0); err != nil {
					return err
				}
				if op == "remove" {
					if err = user.User().ResetPassword(ctx, []int64{id}, newPassword, ""); err != nil {
						return fmt.Errorf("ordinary after removal: %w", err)
					}
				}
				return checkInbox(ctx, tx, id, 1)
			})
		})
	}
}

func TestProfileContactsRequireConfirmationPostgres(t *testing.T) {
	withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		target := do.AdminUser{TenantId: tenant, Id: f.Actor}
		profile := model.UpdateCurrentUserProfileInput{RealName: "新姓名", Email: "old@example.org", Phone: "13900000001"}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Data(g.Map{"email": profile.Email, "phone": profile.Phone, "email_verified_at": gtime.Now(), "phone_verified_at": gtime.Now()}).Update(); err != nil {
			return err
		}
		if err := user.User().UpdateCurrentProfile(ctx, profile); err != nil {
			return err
		}
		if err := checkInbox(ctx, tx, f.Actor, 0); err != nil {
			return err
		}
		profile.Email = "New@example.org"
		if err := user.User().UpdateCurrentProfile(ctx, profile); gerror.Code(err).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("profile must challenge: %v", err)
		}
		verified, err := protection.Confirm(ctx, operatorPassword)
		if err != nil {
			return err
		}
		if err = user.User().UpdateCurrentProfile(verified, profile); err != nil {
			return err
		}
		row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Fields("email,email_verified_at,phone_verified_at").One()
		if err != nil {
			return err
		}
		if row["email"].String() != profile.Email || !row["email_verified_at"].IsNil() || row["phone_verified_at"].IsNil() {
			return fmt.Errorf("changed contact verification was not invalidated independently")
		}
		if err = checkInbox(ctx, tx, f.Actor, 1); err != nil {
			return err
		}
		if err = user.User().Edit(ctx, &model.UserEditInput{Id: f.User, Username: f.Username, RealName: "普通", Status: 1, Email: "new-ordinary@example.org"}); err != nil {
			return err
		}
		return checkInbox(ctx, tx, f.User, 0)
	})
}

// 生效的身份源映射也可以是账号唯一的管理权限。
func TestRemovingIdentityMappingRequiresConfirmationPostgres(t *testing.T) {
	withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:8888"})
		rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, resetCode)
		if err != nil {
			return err
		}
		cfg := directory.Config{Kind: "oidc", AppID: "app", Secret: "secret", IssuerURL: "https://id.example", RedirectURL: "http://localhost:8888/admin/auth/identity-callback", AllowedGroups: []string{"staff"}, Federation: &directory.FederationConfig{AuthorizationURL: "https://id.example/authorize", TokenURL: "https://id.example/token", UserInfoURL: "https://id.example/me", Fields: directory.ClaimMapping{Subject: "/sub", Groups: "/groups"}}}
		source := identity.IdentitySource()
		id, err := source.Save(ctx, model.IdentitySourceInput{Name: "Permission mapping", Kind: "oidc", Status: 1, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: cfg,
			Mappings: []model.IdentityMapping{{ExternalGroup: "staff", RoleId: rid}}})
		if err != nil {
			return err
		}
		out, err := source.Detail(ctx, id)
		if err != nil {
			return err
		}
		input := out.IdentitySourceInput
		mapping, err := dao.AdminIdentityMapping.Ctx(ctx).TX(tx).Where(do.AdminIdentityMapping{TenantId: tenant, SourceId: id}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{IdentitySourceId: id, LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		ext := snowflake.GenID()
		if _, err = dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{TenantId: tenant, Id: ext, SourceId: id, ExternalId: "mapped", UserId: f.User, Username: f.Username, Status: "active", SourceVersion: input.Version, ValidUntil: bizfixture.HoursFromNow(1)}).Insert(); err != nil {
			return err
		}
		if _, err = dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Data(do.AdminIdentityRoleGrant{TenantId: tenant, Id: snowflake.GenID(), SourceId: id, IdentityId: ext, MappingId: mapping.Int64(), UserId: f.User, RoleId: rid}).Insert(); err != nil {
			return err
		}
		input.Mappings = nil
		save := func(ctx context.Context) error {
			return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error { _, err := source.Save(ctx, input); return err })
		}
		if err = save(ctx); gerror.Code(err).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("removing mapping must challenge: %v", err)
		}
		if ok, e := guard.IsPrivilegedAccountTx(ctx, tx, tenant, f.User); e != nil || !ok {
			return fmt.Errorf("mapping did not roll back: %v", e)
		}
		verified, err := protection.Confirm(ctx, operatorPassword)
		if err != nil {
			return err
		}
		if err = save(verified); err != nil {
			return err
		}
		return checkInbox(ctx, tx, f.User, 1)
	})
}

func TestLargeRoleLossNotifiesEveryMemberPostgres(t *testing.T) {
	withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, resetCode)
		if err != nil {
			return err
		}
		const count = 501
		users := make([]do.AdminUser, 0, count)
		grants := make([]do.AdminUserRole, 0, count)
		ids := make([]int64, 0, count)
		for range count {
			id := snowflake.GenID()
			ids = append(ids, id)
			users = append(users, do.AdminUser{TenantId: tenant, Id: id, Username: fmt.Sprintf("test_%d", id), Password: "unused", Status: 1})
			grants = append(grants, do.AdminUserRole{TenantId: tenant, Id: snowflake.GenID(), RoleId: rid, UserId: id})
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(users).Insert(); err != nil {
			return err
		}
		if _, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(grants).Insert(); err != nil {
			return err
		}
		verified, err := protection.Confirm(ctx, operatorPassword)
		if err != nil {
			return err
		}
		if err = role.Role().SetStatus(verified, []int64{rid}, consts.StatusDisabled); err != nil {
			return err
		}
		n, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant}).WhereIn("user_id", ids).Fields("DISTINCT user_id").Array()
		if err != nil {
			return err
		}
		if len(n) != count {
			return fmt.Errorf("delivered to %d of %d affected users", len(n), count)
		}
		return nil
	})
}

func TestEditingAdministratorContactsPostgres(t *testing.T) {
	withOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rid, err := bizfixture.InsertRoleWithMenus(ctx, tx, 1, resetCode)
		if err != nil {
			return err
		}
		id, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, rid)
		if err != nil {
			return err
		}
		data := model.UserEditInput{Id: id, Username: fmt.Sprintf("grant_effect_%d", id), RealName: "新姓名", Status: 1}
		if err = user.User().Edit(ctx, &data); err != nil {
			return err
		}
		data.Phone = "13900000002"
		if err = user.User().Edit(ctx, &data); gerror.Code(err).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("editing a protected phone must challenge: %v", err)
		}
		if err = checkInbox(ctx, tx, id, 0); err != nil {
			return err
		}
		verified, err := protection.Confirm(ctx, operatorPassword)
		if err != nil {
			return err
		}
		if err = user.User().Edit(verified, &data); err != nil {
			return err
		}
		return checkInbox(ctx, tx, id, 1)
	})
}
