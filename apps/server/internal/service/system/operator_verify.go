package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/inputerror"
	"vogo/internal/security/passwordcheck"
	"vogo/internal/tenancy"
)

// VerifyCurrentAdmin 是敏感操作前的再次核验：核对当前后台账号的密码；账号开了两步验证时还要核对动态码（不接受恢复码）。
// 与修改密码共用核对当前密码的限流和校验名额。
func VerifyCurrentAdmin(ctx context.Context, password, code string) error {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	attempt, err := currentPasswordRate(ctx, tenantId, userId)
	if err != nil {
		return err
	}
	defer attempt.settle()
	release, err := loginPasswordSlots.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := loadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if !passwordcheck.Matches(state.Password, password) {
			attempt.fail()
			return inputerror.New(consts.CodePasswordWrong, "auth.current_password_incorrect")
		}
		if !state.enabled() {
			return nil
		}
		if strings.TrimSpace(code) == "" {
			return inputerror.Invalid("auth.reverify_mfa_code_required")
		}
		_, ok, err := verifyAccountMfaCodeTx(ctx, tx, state, code, false)
		if err != nil {
			return err
		}
		if !ok {
			attempt.fail()
			return inputerror.Invalid("auth.reverify_mfa_code_incorrect")
		}
		return nil
	})
}
