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
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/passwordreset"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const operatorPassword = "Account-Operator-36!"

func setupOperator(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
	hash, err := systemcredential.HashPassword(operatorPassword)
	if err != nil {
		return err
	}
	_, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(do.AdminUser{Password: hash}).Update()
	return err
}

func TestSecurityScopeAndStepUpPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := setupOperator(ctx, tx, f); err != nil {
			return err
		}
		// 开启要求只会加强保护，不复核；取消个人要求会削弱保护，必须复核。
		c := model.SecurityCommand{Action: "require-mfa", IDs: []int64{f.Actor}}
		if err := Apply(ctx, c); err == nil {
			t.Fatal("operator changed their own policy")
		}
		c.IDs = []int64{f.User}
		if err := Apply(ctx, c); err != nil {
			return err
		}
		weaken := model.SecurityCommand{Action: "cancel-mfa", IDs: []int64{f.User}, Password: "incorrect"}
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
		weaken.Password = operatorPassword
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
		if err := setupOperator(ctx, tx, f); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"system:user:delivery"}); err != nil {
			return err
		}
		if err := Apply(ctx, model.SecurityCommand{Action: "require-mfa", IDs: []int64{f.User}, Password: operatorPassword}); err == nil {
			t.Fatal("delivery granted write access to policy")
		}
		return nil
	})
}

func TestMemberPolicyAndVerifiedDeliveryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := setupOperator(ctx, tx, f); err != nil {
			return err
		}
		id := snowflake.GenID()
		username := fmt.Sprintf("account_%d", id)
		tenant := consts.DefaultTenantId
		where := do.TenantMember{Id: id, TenantId: tenant}
		_, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{TenantId: tenant, Id: id, UserId: fmt.Sprintf("id%08d", id%100000000), Username: username, Password: "unusable-test-hash", LocalLoginEnabled: true, Phone: "13900000001", Email: "test@example.com", Status: 1, CreatedBy: f.Actor}).Insert()
		if err != nil {
			return err
		}
		c := model.SecurityCommand{Action: "require", Member: true, IDs: []int64{id}, Password: operatorPassword}
		for _, action := range []string{"require", "cancel", "lock", "clear-failures", "unlock", "require-mfa", "cancel-mfa"} {
			c.Action = action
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
		if Apply(ctx, c) == nil {
			t.Fatal("forced password on a passwordless account")
		}
		return nil
	})
}

func TestIndividualDeviceDoesNotExposeSessionOrSignOutOtherDevicesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := setupOperator(ctx, tx, f); err != nil {
			return err
		}
		tenant := consts.DefaultTenantId
		online := systemsession.Online()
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
		cmd := model.SecurityCommand{Action: "device", IDs: []int64{f.User}, Device: systemsession.DeviceKey(tenant, f.Actor, "alpha-session"), Password: operatorPassword}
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
		if online.MatchSession(ctx, tenant, f.User, "alpha-session") || !online.MatchSession(ctx, tenant, f.User, "beta-session") {
			t.Fatal("selective logout failed")
		}
		return nil
	})
}

// 后台账号的锁定、解锁、全部下线走用户管理和在线用户的同一份实现；账号登录不了时不能发站内提醒。
func TestAdminLockSharesUserManagementAndRemindersNeedSignInPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := setupOperator(ctx, tx, f); err != nil {
			return err
		}
		apply := func(action string, until *gtime.Time) error {
			return Apply(ctx, model.SecurityCommand{Action: action, IDs: []int64{f.User}, Until: until, Password: operatorPassword})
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
