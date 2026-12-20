package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

// MfaReset 管理员重置其他账号的二次验证。
func (c *ControllerV1) MfaReset(ctx context.Context, req *v1.MfaResetReq) (*v1.MfaResetRes, error) {
	if err := c.userSvc.ResetMfa(ctx, req.Id, req.OperatorCode); err != nil {
		return nil, err
	}
	accountsecurity.RecordCompleted(ctx, false, "reset-mfa", req.Id)
	return &v1.MfaResetRes{}, nil
}
