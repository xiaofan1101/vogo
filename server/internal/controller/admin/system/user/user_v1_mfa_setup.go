package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// MfaSetup 开始绑定二次验证。
func (c *ControllerV1) MfaSetup(ctx context.Context, _ *v1.MfaSetupReq) (*v1.MfaSetupRes, error) {
	setup, err := c.accountMfaSvc.Setup(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.MfaSetupRes{OtpauthUri: setup.OtpauthURI, Secret: setup.Secret, Issuer: setup.Issuer, Account: setup.Account}, nil
}
