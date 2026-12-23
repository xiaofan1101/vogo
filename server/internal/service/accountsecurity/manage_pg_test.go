package accountsecurity

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/passwordreset"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func assertMfaPolicyBlocked(t *testing.T, ctx context.Context, c model.SecurityCommand, bound bool, available func(bool)) {
	t.Helper()
	available(false)
	defer available(true)
	err := Apply(ctx, c)
	if msg, ok := inputerror.Message(err); !ok || msg.Key != "auth.mfa_not_supported" {
		t.Fatalf("%s without MFA support: %v", c.Action, err)
	}
	for _, id := range c.IDs {
		state, err := Overview(ctx, c.Member, id)
		if err != nil {
			t.Fatal(err)
		}
		if state.MfaRequired || state.MfaEnabled != bound {
			t.Fatalf("rejected %s changed MFA policy or binding", c.Action)
		}
	}
}

func TestMfaRequirementActionsPostgres(t *testing.T) {
	available := envelope.UseProbeKeyForTest(t)
	for _, member := range []bool{false, true} {
		t.Run(realm(member), func(t *testing.T) {
			bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				const tenant = consts.DefaultTenantId
				id := f.User
				if member {
					id = snowflake.GenID()
					_, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{
						Id: id, TenantId: tenant, UserId: fmt.Sprintf("id%08d", id%100000000),
						Username: fmt.Sprintf("account_%d", id), Password: "unusable-test-hash", LocalLoginEnabled: true,
						Status: 1, CreatedBy: f.Actor,
					}).Insert()
					if err != nil {
						return err
					}
				}
				c := model.SecurityCommand{Action: "require-mfa", Member: member, IDs: []int64{id}}
				assertMfaPolicyBlocked(t, ctx, c, false, available)
				if member {
					_, sealed, err := systemcredential.NewMfaSecret(ctx, systemcredential.MemberMfaTenant(tenant), id)
					if err != nil {
						return err
					}
					if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: id}).
						Data(do.TenantMember{MfaEnabledAt: gtime.Now(), MfaSecret: sealed}).Update(); err != nil {
						return err
					}
				} else if _, err := bizfixture.EnableOperatorMfa(ctx, tx, tenant, id); err != nil {
					return err
				}
				c.Action, c.OperatorCode = "rebind", f.OperatorCode
				assertMfaPolicyBlocked(t, ctx, c, true, available)
				if len(f.OperationLog.Changes()) != 0 {
					t.Fatal("a rejected action recorded a successful change")
				}
				// 恢复服务后，同一个尚未被消费的操作人动态码可以正常提交。
				if err := Apply(ctx, c); err != nil {
					return err
				}
				state, err := Overview(ctx, member, id)
				if err != nil {
					return err
				}
				if !state.MfaRequired || state.MfaEnabled {
					t.Fatal("rebind did not clear the original factor and require enrollment")
				}
				return nil
			})
		})
	}
}

func TestSecurityScopeAndStepUpPostgres(t *testing.T) {
	envelope.UseProbeKeyForTest(t)
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 开启要求只会加强保护，不复核；取消个人要求会削弱保护，必须复核。
		c := model.SecurityCommand{Action: "require-mfa", IDs: []int64{f.Actor}}
		if err := Apply(ctx, c); err == nil {
			t.Fatal("operator changed their own policy")
		}
		c.IDs = []int64{f.User}
		if err := Apply(ctx, c); err != nil {
			return err
		}
		weaken := model.SecurityCommand{Action: "cancel-mfa", IDs: []int64{f.User}, OperatorCode: "incorrect"}
		if err := Apply(ctx, weaken); err == nil {
			t.Fatal("must verify the operator before weakening protection")
		}
		got, err := Overview(ctx, false, f.User)
		if err != nil {
			return err
		}
		if !got.MfaRequired || got.MfaEnabled {
			t.Fatal("requiring MFA must not enable a factor")
		}
		c.Action = "validity"
		c.Until = gtime.New(time.Now().Add(time.Hour))
		if err := Apply(ctx, c); err != nil {
			return err
		}
		c.Until = nil
		if err := Apply(ctx, c); err != nil {
			return err
		}
		got, err = Overview(ctx, false, f.User)
		if err != nil {
			return err
		}
		if got.ValidUntil != "" {
			t.Fatal("clearing validity retained the old value")
		}
		if len(f.OperationLog.Changes()) != 3 {
			t.Fatal("only successful actions should be audited")
		}
		weaken.OperatorCode = f.OperatorCode
		if err := Apply(ctx, weaken); err != nil {
			return err
		}
		if got, err = Overview(ctx, false, f.User); err != nil {
			return err
		}
		if got.MfaRequired {
			t.Fatal("cancelling the requirement did not apply")
		}
		return nil
	})
}

func TestSecurityPermissionIsActionSpecificPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:user:delivery"}); err != nil {
			return err
		}
		if err := Apply(ctx, model.SecurityCommand{Action: "require-mfa", IDs: []int64{f.User}}); err == nil {
			t.Fatal("delivery granted write access to policy")
		}
		return nil
	})
}

func TestMemberPolicyAndVerifiedDeliveryPostgres(t *testing.T) {
	envelope.UseProbeKeyForTest(t)
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		username := fmt.Sprintf("account_%d", id)
		tenant := consts.DefaultTenantId
		where := do.TenantMember{Id: id, TenantId: tenant}
		_, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{TenantId: tenant, Id: id, UserId: fmt.Sprintf("id%08d", id%100000000), Username: username, Password: "unusable-test-hash", LocalLoginEnabled: true, Phone: "13900000001", Email: "test@example.com", Status: 1, CreatedBy: f.Actor}).Insert()
		if err != nil {
			return err
		}
		c := model.SecurityCommand{Action: "require", Member: true, IDs: []int64{id}}
		for _, action := range []string{"require", "cancel", "lock", "clear-failures", "unlock", "require-mfa", "cancel-mfa"} {
			c.Action = action
			if action == "cancel-mfa" {
				c.OperatorCode = f.OperatorCode
			}
			if action == "lock" {
				c.Until = gtime.New(time.Now().Add(time.Hour))
			}
			if err := Apply(ctx, c); err != nil {
				return fmt.Errorf("%s: %w", action, err)
			}
			o, err := Overview(ctx, true, id)
			if err != nil {
				return err
			}
			if o.ChangeRequested != (action == "require") || o.MfaRequired != (action == "require-mfa") || (o.LockedUntil != "") != (action == "lock" || action == "clear-failures") {
				return fmt.Errorf("unexpected security state after %s", action)
			}
			if o.Mail != "t***@example.com" || o.LoginPhone != "" || o.PhoneVerified {
				return fmt.Errorf("contact phone is not a sign-in credential")
			}
		}
		a, err := loadTx(ctx, tx, true, id, false)
		if err != nil {
			return err
		}
		for _, action := range []string{"reset-sms", "reset-email", "verify-phone"} {
			if _, err = a.prepareTx(ctx, tx, action); err == nil {
				return fmt.Errorf("%s must fail for unverified contact", action)
			}
		}
		d, err := a.prepareTx(ctx, tx, "invite")
		if err != nil {
			return err
		}
		code, err := passwordreset.Issue(ctx, d.subject, id)
		if err != nil {
			return err
		}
		reset, err := a.resetSubject(false)
		if err != nil {
			return err
		}
		if passwordreset.Verify(ctx, reset, id, code) == nil {
			t.Fatal("invite worked as password reset")
		}
		if err := passwordreset.Cancel(ctx, d.subject); err != nil {
			return err
		}
		if passwordreset.Verify(ctx, d.subject, id, code) == nil {
			t.Fatal("revoked invite still valid")
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Data(do.TenantMember{LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		c.Action = "require"
		c.OperatorCode = ""
		if Apply(ctx, c) == nil {
			t.Fatal("forced password on a passwordless account")
		}
		return nil
	})
}

func TestIndividualDeviceDoesNotExposeSessionOrSignOutOtherDevicesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		online := systemsession.New()
		defer online.CleanupSession(ctx, tenant, f.User)
		for _, sid := range []string{"alpha-session", "beta-session"} {
			if err := online.SaveSession(ctx, tenant, f.User, sid, f.Username, "", "127.0.0.1", "Browser", 300, false); err != nil {
				return err
			}
		}
		o, err := Overview(ctx, false, f.User)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(o)
		if len(o.Devices) != 2 || strings.Contains(string(raw), "-session") {
			t.Fatal("device overview omitted a device or disclosed a session")
		}
		cmd := model.SecurityCommand{Action: "device", IDs: []int64{f.User}, Device: systemsession.DeviceKey(tenant, f.Actor, "alpha-session")}
		if err = Apply(ctx, cmd); err == nil {
			t.Fatal("wrong account device was accepted")
		}
		if len(f.OperationLog.Changes()) != 0 {
			t.Fatal("nonexistent device logged as a completed security action")
		}
		cmd.Device = systemsession.DeviceKey(tenant, f.User, "alpha-session")
		if err = Apply(ctx, cmd); err != nil {
			return err
		}
		for session, want := range map[string]bool{"alpha-session": false, "beta-session": true} {
			if active, err := online.MatchSession(ctx, tenant, f.User, session); err != nil || active != want {
				t.Fatalf("selective logout failed: %s active=%v (%v)", session, active, err)
			}
		}
		return nil
	})
}

// 后台账号的锁定、解锁、全部下线走用户管理和在线用户的同一份实现；账号登录不了时不能发站内提醒。
func TestAdminLockSharesUserManagementAndRemindersNeedSignInPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		apply := func(action string, until *gtime.Time) error {
			return Apply(ctx, model.SecurityCommand{Action: action, IDs: []int64{f.User}, Until: until})
		}
		state := func() (*model.AccountSecurity, error) { return Overview(ctx, false, f.User) }
		if err := apply("lock", gtime.New(time.Now().Add(time.Hour))); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		o, err := state()
		if err != nil {
			return err
		}
		if o.LockedUntil == "" || o.Active {
			return fmt.Errorf("lock did not apply: %+v", o)
		}
		if err := apply("notify", nil); err == nil {
			return fmt.Errorf("a locked account cannot read in-app reminders")
		}
		if err := apply("unlock", nil); err != nil {
			return fmt.Errorf("unlock: %w", err)
		}
		if o, err = state(); err != nil {
			return err
		}
		if o.LockedUntil != "" || !o.Active {
			return fmt.Errorf("unlock did not apply: %+v", o)
		}
		if err := apply("notify", nil); err != nil {
			return fmt.Errorf("notify: %w", err)
		}
		before, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil {
			return err
		}
		if err := apply("kick", nil); err != nil {
			return fmt.Errorf("kick: %w", err)
		}
		after, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil {
			return err
		}
		if after <= before {
			return fmt.Errorf("kick must end every session: version %d -> %d", before, after)
		}
		return nil
	})
}

func TestSecurityOverviewOnlyShowsAuthorizedCurrentUsernamePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:user:security", "member:tenant-member:security"}); err != nil {
			return err
		}
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		id := snowflake.GenID()
		name := fmt.Sprintf("security_member_%d", id)
		if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: fmt.Sprintf("id%08d", id%100000000), Username: name, Password: "unusable-test-hash", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		for _, hidden := range []bool{false, true} {
			if hidden {
				if err = bizfixture.SetRoleFieldPermissions(ctx, tx, role, "system:user.username:hidden", "member:tenant-member.username:hidden"); err != nil {
					return err
				}
			}
			for _, tc := range []struct {
				member bool
				id     int64
				name   string
			}{{false, f.Actor, f.Username + "_actor"}, {true, id, name}} {
				summary, err := Overview(ctx, tc.member, tc.id)
				if err != nil {
					return err
				}
				want := tc.name
				if hidden {
					want = ""
				}
				if summary.Username != want {
					t.Errorf("unexpected current username visibility for %s with hidden=%v", realm(tc.member), hidden)
				}
			}
		}
		return nil
	})
}
