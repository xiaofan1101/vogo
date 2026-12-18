// Package protection 保护管理员账号的凭据、联系方式和管理权限。
package protection

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	systemauth "vogo/internal/service/system/auth"
	systemguard "vogo/internal/service/system/guard"
)

type confirmationKey struct{}
type confirmation struct {
	tenant string
	actor  int64
}

// Confirm 只把本次请求的复核结果传给服务，密码不写入上下文或审计对象。
func Confirm(ctx context.Context, password string) (context.Context, error) {
	if password == "" {
		return ctx, nil
	}
	if err := systemauth.Auth().VerifyOperator(ctx, password); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, confirmationKey{}, confirmation{bizctx.TenantID(ctx), bizctx.UserID(ctx)}), nil
}

// Require 在事务内判定确实需要复核时调用。身份源账号由 VerifyOperator 按原规则处理。
func Require(ctx context.Context) error {
	if proof, ok := ctx.Value(confirmationKey{}).(confirmation); ok && proof.actor == bizctx.UserID(ctx) && proof.tenant == bizctx.TenantID(ctx) {
		return nil
	}
	err := systemauth.Auth().VerifyOperator(ctx, "")
	if msg, ok := inputerror.Message(err); ok && msg.Key == "auth.login_password_required" {
		return inputerror.New(consts.CodeStepUpRequired, "auth.step_up_required")
	}
	return err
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
