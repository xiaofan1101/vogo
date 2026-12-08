package credential

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/passwordcheck"
	"vogo/internal/library/tenancy"
)

// VerifyCurrentAdmin 是敏感操作前的再次核验：核对当前后台账号的密码；账号开了两步验证时还要核对动态码（不接受恢复码）。
// 与修改密码共用核对当前密码的限流和校验名额。
func VerifyCurrentAdmin(ctx context.Context, password, code string) error {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	attempt, err := CurrentPasswordRate(ctx, tenantId, userId)
	if err != nil {
		return err
	}
	defer attempt.Settle()
	release, err := LoginPasswordSlots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if !passwordcheck.Matches(state.Password, password) {
			attempt.Fail()
			return inputerror.New(consts.CodePasswordWrong, "auth.current_password_incorrect")
		}
		if !state.Enabled() {
			return nil
		}
		if strings.TrimSpace(code) == "" {
			return inputerror.Invalid("auth.reverify_mfa_code_required")
		}
		_, ok, err := VerifyAccountMfaCodeTx(ctx, tx, state, code, false)
		if err != nil {
			return err
		}
		if !ok {
			attempt.Fail()
			return inputerror.Invalid("auth.reverify_mfa_code_incorrect")
		}
		return nil
	})
}
