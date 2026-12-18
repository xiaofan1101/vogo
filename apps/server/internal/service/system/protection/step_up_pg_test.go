package protection_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/system/credential"
	"vogo/internal/service/system/protection"
	"vogo/internal/test/bizfixture"
)

func TestOperatorMfaStepUpPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	ctx := ct.ActorContext()
	update := func(data do.AdminUser) {
		ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: ct.ID, Id: ct.Actor}).Data(data).Update()
			return err
		})
	}
	check := func(err error, code int, reason string) {
		t.Helper()
		msg, ok := inputerror.Message(err)
		if !ok || msg.Key != reason || code != 0 && gerror.Code(err).Code() != code {
			t.Fatalf("want %d %s, got %v", code, reason, err)
		}
	}
	check(protection.Require(ctx), consts.CodeStepUpMfaRequired, "auth.step_up_mfa_not_enabled")
	update(do.AdminUser{IdentitySourceId: 123, LocalLoginEnabled: false})
	check(protection.Require(ctx), consts.CodeStepUpMfaRequired, "auth.step_up_mfa_not_enabled")
	secret, sealed, err := credential.NewMfaSecret(ctx, ct.ID, ct.Actor)
	if err != nil {
		t.Fatal(err)
	}
	recovery, hashes, err := credential.NewMfaRecoveryCodes(ctx, ct.ID, ct.Actor)
	if err != nil {
		t.Fatal(err)
	}
	update(do.AdminUser{MfaEnabledAt: gtime.Now(), MfaSecret: sealed, MfaRecoveryCodes: gjson.New(hashes)})
	check(protection.Require(ctx), consts.CodeStepUpRequired, "auth.step_up_required")
	// 恢复码不能用于复核，也不能消耗掉登录所需的恢复码。
	_, err = protection.Confirm(ctx, recovery[0])
	check(err, 0, "auth.mfa_code_incorrect")
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		state, err := credential.LoadAccountMfaStateTx(ctx, tx, ct.ID, ct.Actor)
		if err != nil {
			return err
		}
		if len(state.RecoveryHashes()) != len(recovery) {
			return errors.New("step-up consumed a recovery code")
		}
		return nil
	})
	code := accountmfa.CodeAt(secret, accountmfa.StepAt(time.Now()))
	rollback := errors.New("rollback after verification")
	err = tenancy.Service().WithTenantContext(ctx, ct.ID, func(ctx context.Context, tx gdb.TX) error {
		verified, err := protection.Confirm(ctx, code)
		if err != nil {
			return err
		}
		if err = protection.Require(verified); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	for i := 0; i < credential.CurrentPasswordAccountLimit-1; i++ {
		_, err = protection.Confirm(ctx, code)
		check(err, 0, "auth.mfa_code_incorrect")
	}
	_, err = protection.Confirm(ctx, code)
	check(err, 0, "auth.verify_too_frequent")
}

func TestStepUpUnavailablePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	ctx := ct.ActorContext()
	check := func(err error) {
		t.Helper()
		msg, ok := inputerror.Message(err)
		if !ok || msg.Key != "auth.mfa_unavailable" || gerror.Code(err).Code() != consts.CodeStepUpMfaRequired {
			t.Fatalf("unexpected unavailable response: %v", err)
		}
	}
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: ct.ID, Id: ct.Actor}).Data(do.AdminUser{MfaEnabledAt: gtime.Now(), MfaSecret: "invalid"}).Update()
		return err
	})
	check(protection.Require(ctx))
	_, err := protection.Confirm(ctx, "123456")
	check(err)
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		return credential.UpdateAccountMfaTx(ctx, tx, credential.AccountMfaState{TenantId: ct.ID, Id: ct.Actor}, credential.ClearedAccountMfaColumns())
	})
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
	check(protection.Require(ctx))
}

func TestConcurrentStepUpConsumesCodeOncePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	var code string
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		var err error
		code, err = bizfixture.EnableOperatorMfa(ctx, tx, ct.ID, ct.Actor)
		return err
	})
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- protection.VerifyOperatorCode(ct.ActorContext(), code)
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first == nil {
		first, second = second, first
	}
	if msg, ok := inputerror.Message(first); !ok || msg.Key != "auth.mfa_code_incorrect" || second != nil {
		t.Fatalf("expected one success and one replay rejection, got %v and %v", first, second)
	}
}
