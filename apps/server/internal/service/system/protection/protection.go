// Package protection 保护管理员账号的凭据、联系方式和管理权限。
package protection

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
)

type confirmationKey struct{}
type confirmation struct {
	tenant string
	actor  int64
}

// Confirm 在独立事务消费动态码，业务回滚不会恢复已使用的时间步。
// 只在当前请求传递操作人和租户，不保存验证码或跨请求的复核凭证。
func Confirm(ctx context.Context, code string) (context.Context, error) {
	if code == "" {
		return ctx, nil
	}
	tenant, actor := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	attempt, err := systemcredential.AccountMfaRate(ctx, tenant, actor)
	if err != nil {
		return ctx, err
	}
	defer attempt.Settle()
	err = tenancy.Service().WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenant, actor)
		if err != nil {
			return err
		}
		if !state.Enabled() || !envelope.Configured(ctx) {
			return challenge(ctx, state)
		}
		if len(code) != accountmfa.CodeDigits || !accountmfa.LooksLikeCode(code) {
			attempt.Fail()
			return systemcredential.AccountMfaCodeError()
		}
		_, ok, err := systemcredential.VerifyAccountMfaCodeTx(ctx, tx, state, code, false)
		if err != nil {
			if msg, ok := inputerror.Message(err); ok && msg.Key == "auth.mfa_unavailable" {
				return inputerror.New(consts.CodeStepUpMfaRequired, msg.Key)
			}
			return err
		}
		if !ok {
			attempt.Fail()
			return systemcredential.AccountMfaCodeError()
		}
		return nil
	})
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, confirmationKey{}, confirmation{tenant, actor}), nil
}

func challenge(ctx context.Context, state systemcredential.AccountMfaState) error {
	if !systemcredential.AccountMfaAvailable(ctx, state) {
		return inputerror.New(consts.CodeStepUpMfaRequired, "auth.mfa_unavailable")
	}
	if !state.Enabled() {
		return inputerror.New(consts.CodeStepUpMfaRequired, "auth.step_up_mfa_not_enabled")
	}
	return inputerror.New(consts.CodeStepUpRequired, "auth.step_up_required")
}

// Require 仅在业务判定确实需要复核时调用，未复核时区分待输入、待绑定和服务不可用。
func Require(ctx context.Context) error {
	tenant, actor := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	if proof, ok := ctx.Value(confirmationKey{}).(confirmation); ok && proof.actor == actor && proof.tenant == tenant {
		return nil
	}
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.ReadAccountMfaStateTx(ctx, tx, tenant, actor)
		if err != nil {
			return err
		}
		return challenge(ctx, state)
	})
}

// VerifyOperatorCode 用于始终需要复核的操作。
func VerifyOperatorCode(ctx context.Context, code string) error {
	verified, err := Confirm(ctx, code)
	if err != nil {
		return err
	}
	return Require(verified)
}

// Write 在服务自己提交或并入请求事务两种情况下，均只在最外层提交后运行通知。
func Write(ctx context.Context, tenant string, fn func(context.Context, gdb.TX) error) error {
	scoped, committed := tenancy.WithAfterCommitHooks(ctx)
	if err := tenancy.Service().WithTenantContext(scoped, tenant, fn); err != nil {
		return err
	}
	tenancy.AfterCommit(ctx, committed)
	return nil
}

// GrantChange 必须在取得其他行锁前调用。只有原有管理权限全部失去才需要复核。
func GrantChange(ctx context.Context, tenant string, track bool, fn func(context.Context, gdb.TX) error) error {
	if !track {
		return tenancy.Service().WithTenantContext(ctx, tenant, fn)
	}
	return Write(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := systemguard.LockTenantGrantTx(ctx, tx, tenant); err != nil {
			return err
		}
		before, err := systemguard.PrivilegedAccountIdsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if err = fn(ctx, tx); err != nil {
			return err
		}
		if len(before) == 0 {
			return nil
		}
		after, err := systemguard.PrivilegedAccountIdsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		lost := slices.DeleteFunc(before, func(id int64) bool { _, ok := slices.BinarySearch(after, id); return ok })
		if len(lost) == 0 {
			return nil
		}
		if err = Require(ctx); err != nil {
			return err
		}
		return notifyTx(ctx, tx, tenant, lost, privilegeRemoved, change{})
	})
}
