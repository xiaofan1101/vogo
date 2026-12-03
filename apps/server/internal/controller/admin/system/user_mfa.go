package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

// MfaStatus 查看当前账号的二次验证状态。
func (c *cUser) MfaStatus(ctx context.Context, _ *v1.UserMfaStatusReq) (*v1.UserMfaStatusRes, error) {
	status, err := systemservice.AccountMfa().Status(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserMfaStatusRes{
		Enabled: status.Enabled, Available: status.Available, Required: status.Required,
		EnabledAt: status.EnabledAt, RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}, nil
}

// MfaSetup 开始绑定二次验证。
func (c *cUser) MfaSetup(ctx context.Context, _ *v1.UserMfaSetupReq) (*v1.UserMfaSetupRes, error) {
	setup, err := systemservice.AccountMfa().Setup(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserMfaSetupRes{OtpauthUri: setup.OtpauthURI, Secret: setup.Secret, Issuer: setup.Issuer, Account: setup.Account}, nil
}

// MfaEnable 确认动态码并开启二次验证。
func (c *cUser) MfaEnable(ctx context.Context, req *v1.UserMfaEnableReq) (*v1.UserMfaEnableRes, error) {
	codes, err := systemservice.AccountMfa().Enable(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.UserMfaEnableRes{RecoveryCodes: codes}, nil
}

// MfaDisable 关闭二次验证。
func (c *cUser) MfaDisable(ctx context.Context, req *v1.UserMfaDisableReq) (*v1.UserMfaDisableRes, error) {
	if err := systemservice.AccountMfa().Disable(ctx, model.AccountMfaDisableInput{Password: req.Password, Code: req.Code}); err != nil {
		return nil, err
	}
	return &v1.UserMfaDisableRes{}, nil
}

// MfaRecoveryCodes 重新生成恢复码。
func (c *cUser) MfaRecoveryCodes(ctx context.Context, req *v1.UserMfaRecoveryCodesReq) (*v1.UserMfaRecoveryCodesRes, error) {
	codes, err := systemservice.AccountMfa().RegenerateRecoveryCodes(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.UserMfaRecoveryCodesRes{RecoveryCodes: codes}, nil
}

// MfaReset 管理员重置其他账号的二次验证。
func (c *cUser) MfaReset(ctx context.Context, req *v1.UserMfaResetReq) (*v1.UserMfaResetRes, error) {
	if err := systemservice.User().ResetMfa(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.UserMfaResetRes{}, nil
}
