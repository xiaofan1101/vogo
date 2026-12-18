package user

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/accountmfa"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/utility/passwordcheck"
)

// defaultMfaIssuer 是租户没有系统名称时验证器里显示的发行方。
const defaultMfaIssuer = "Vogo"

type sAccountMfa struct{}

var accountMfaService = &sAccountMfa{}

// AccountMfa 是当前登录账号自己的二次验证管理：查看状态、绑定、关闭、重新生成恢复码。
func AccountMfa() *sAccountMfa {
	return accountMfaService
}

// Status 返回当前账号的二次验证状态。
func (s *sAccountMfa) Status(ctx context.Context) (*model.AccountMfaStatus, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	var out model.AccountMfaStatus
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		out.Available = state.LocalAccount()
		out.Enabled = state.Enabled()
		out.Required = out.Available && (state.MfaRequired || systemcredential.AdminMfaRequiredTx(ctx, tx, tenantId))
		if out.Enabled {
			out.EnabledAt = state.MfaEnabledAt
			out.RecoveryCodesRemaining = len(state.RecoveryHashes())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Setup 生成新的 TOTP 密钥并保存为待确认的绑定，返回验证器扫码用的 otpauth 链接和可手动输入的密钥。
// 确认一次动态码（Enable）后才真正开启；已开启时要先关闭才能换绑。
func (s *sAccountMfa) Setup(ctx context.Context) (*model.AccountMfaSetup, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	var out model.AccountMfaSetup
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if err := ensureAccountMfaManageable(state); err != nil {
			return err
		}
		if state.Enabled() {
			return inputerror.Invalid("auth.mfa_already_enabled_rebind")
		}
		secret, sealed, err := systemcredential.NewMfaSecret(ctx, tenantId, userId)
		if err != nil {
			return err
		}
		data := systemcredential.ClearedAccountMfaColumns()
		data[dao.AdminUser.Columns().MfaSecret] = sealed
		if err := systemcredential.UpdateAccountMfaTx(ctx, tx, state, data); err != nil {
			return err
		}
		issuer := strings.TrimSpace(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.BrandSystemNameKey, defaultMfaIssuer))
		if issuer == "" {
			issuer = defaultMfaIssuer
		}
		account := state.Username + "@" + tenantId
		out = model.AccountMfaSetup{
			OtpauthURI: accountmfa.KeyURI(issuer, account, secret),
			Secret:     accountmfa.EncodeSecret(secret),
			Issuer:     issuer,
			Account:    account,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Enable 用一次动态码确认待绑定的密钥并开启二次验证，返回 10 个恢复码（只显示这一次，服务端只存哈希）。
func (s *sAccountMfa) Enable(ctx context.Context, code string) ([]string, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	attempt, err := systemcredential.AccountMfaRate(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	defer attempt.Settle()
	var codes []string
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if err := ensureAccountMfaManageable(state); err != nil {
			return err
		}
		if state.Enabled() {
			return inputerror.Invalid("auth.mfa_already_enabled")
		}
		if state.MfaSecret == "" {
			return inputerror.Invalid("auth.mfa_setup_first")
		}
		data, ok, err := systemcredential.MatchAccountTotp(ctx, state, strings.TrimSpace(code))
		if err != nil {
			return err
		}
		if !ok {
			attempt.Fail()
			return systemcredential.AccountMfaCodeError()
		}
		plain, hashes, err := systemcredential.HashRecoveryCodes(ctx, state)
		if err != nil {
			return err
		}
		columns := dao.AdminUser.Columns()
		data[columns.MfaEnabledAt] = gtime.Now()
		data[columns.MfaRecoveryCodes] = systemcredential.RecoveryCodesJSON(hashes)
		if err := systemcredential.UpdateAccountMfaTx(ctx, tx, state, data); err != nil {
			return err
		}
		codes = plain
		return nil
	})
	if err != nil {
		return nil, err
	}
	g.Log().Infof(ctx, "后台账号开启二次验证 tenant=%s user=%d", tenantId, userId)
	return codes, nil
}

// Disable 关闭二次验证：需要当前密码，加上动态码或一个恢复码。租户要求开启时，关闭后下次操作会要求重新绑定。
func (s *sAccountMfa) Disable(ctx context.Context, in model.AccountMfaDisableInput) error {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	// 与修改密码共用核对当前密码的限流和校验名额；只有密码、动态码或恢复码输错才占次数。
	attempt, err := systemcredential.CurrentPasswordRate(ctx, tenantId, userId)
	if err != nil {
		return err
	}
	defer attempt.Settle()
	release, err := systemcredential.LoginPasswordSlots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if state.MfaRequired {
			return inputerror.Invalid("access.mfa_setup_required")
		}
		if !state.Enabled() {
			return inputerror.Invalid("auth.mfa_not_enabled")
		}
		if !passwordcheck.Matches(state.Password, in.Password) {
			attempt.Fail()
			return inputerror.New(consts.CodePasswordWrong, "auth.current_password_incorrect")
		}
		_, ok, err := systemcredential.VerifyAccountMfaCodeTx(ctx, tx, state, in.Code, true)
		if err != nil {
			return err
		}
		if !ok {
			attempt.Fail()
			return inputerror.Invalid("auth.mfa_code_or_recovery_incorrect")
		}
		return systemcredential.UpdateAccountMfaTx(ctx, tx, state, systemcredential.ClearedAccountMfaColumns())
	})
	if err != nil {
		return err
	}
	g.Log().Infof(ctx, "后台账号关闭二次验证 tenant=%s user=%d", tenantId, userId)
	return nil
}

// RegenerateRecoveryCodes 用动态码确认后作废全部旧恢复码，返回新的 10 个（只显示这一次）。
func (s *sAccountMfa) RegenerateRecoveryCodes(ctx context.Context, code string) ([]string, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	attempt, err := systemcredential.AccountMfaRate(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	defer attempt.Settle()
	var codes []string
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if !state.Enabled() {
			return inputerror.Invalid("auth.mfa_not_enabled")
		}
		data, ok, err := systemcredential.MatchAccountTotp(ctx, state, strings.TrimSpace(code))
		if err != nil {
			return err
		}
		if !ok {
			attempt.Fail()
			return systemcredential.AccountMfaCodeError()
		}
		plain, hashes, err := systemcredential.HashRecoveryCodes(ctx, state)
		if err != nil {
			return err
		}
		data[dao.AdminUser.Columns().MfaRecoveryCodes] = systemcredential.RecoveryCodesJSON(hashes)
		if err := systemcredential.UpdateAccountMfaTx(ctx, tx, state, data); err != nil {
			return err
		}
		codes = plain
		return nil
	})
	if err != nil {
		return nil, err
	}
	g.Log().Infof(ctx, "后台账号重新生成二次验证恢复码 tenant=%s user=%d", tenantId, userId)
	return codes, nil
}

// ensureAccountMfaManageable 企业身份源账号的登录安全由身份源负责，不能在本系统绑定二次验证。
func ensureAccountMfaManageable(state systemcredential.AccountMfaState) error {
	if !state.LocalAccount() {
		return inputerror.Invalid("auth.mfa_managed_by_identity_source")
	}
	return nil
}
