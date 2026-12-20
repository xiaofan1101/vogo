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

type AccountMfaService struct {
	configSvc *systemconfig.Service
}

func NewAccountMfaService() *AccountMfaService {
	return &AccountMfaService{
		configSvc: systemconfig.New(),
	}
}

// Status 返回当前账号的二次验证状态。
func (s *AccountMfaService) Status(ctx context.Context) (*model.AccountMfaStatus, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	var out model.AccountMfaStatus
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		out.Available = systemcredential.AccountMfaAvailable(ctx, state)
		out.Enabled = state.Enabled()
		out.Required = state.MfaRequired || systemcredential.AdminMfaRequiredTx(ctx, tx, tenantId)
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
func (s *AccountMfaService) Setup(ctx context.Context) (*model.AccountMfaSetup, error) {
	tenantId, userId := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	var out model.AccountMfaSetup
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		if !systemcredential.AccountMfaAvailable(ctx, state) {
			return inputerror.Invalid("auth.mfa_unavailable")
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
		issuer := strings.TrimSpace(s.configSvc.RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.BrandSystemNameKey, defaultMfaIssuer))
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
func (s *AccountMfaService) Enable(ctx context.Context, code string) ([]string, error) {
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
		if !systemcredential.AccountMfaAvailable(ctx, state) {
			return inputerror.Invalid("auth.mfa_unavailable")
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

// Disable 关闭二次验证：需要动态码或一个恢复码，本地账号还需核对当前密码。租户要求开启时，关闭后下次操作会要求重新绑定。
func (s *AccountMfaService) Disable(ctx context.Context, in model.AccountMfaDisableInput) error {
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
		if state.IdentitySourceId == 0 && in.Password == "" {
			return inputerror.Invalid("user.current_password_required")
		}
		if state.IdentitySourceId == 0 && !passwordcheck.Matches(state.Password, in.Password) {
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
func (s *AccountMfaService) RegenerateRecoveryCodes(ctx context.Context, code string) ([]string, error) {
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
