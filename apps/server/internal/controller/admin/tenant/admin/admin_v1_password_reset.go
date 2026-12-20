package admin

import (
	"context"

	"vogo/api/admin/tenant/admin/v1"
)

// PasswordReset 为租户管理员生成只显示一次的临时密码。
func (c *ControllerV1) PasswordReset(ctx context.Context, req *v1.PasswordResetReq) (res *v1.PasswordResetRes, err error) {
	output, err := c.tenantSvc.ResetAdminPassword(ctx, req.TenantId, req.UserId, req.ClearIpAllowlist, req.OperatorCode)
	if err != nil {
		return nil, err
	}
	return &v1.PasswordResetRes{UserId: output.UserID, Username: output.Username, TemporaryPassword: output.TemporaryPassword, MfaCleared: output.MfaCleared, IpAllowlistCleared: output.IPAllowlistCleared}, nil
}
