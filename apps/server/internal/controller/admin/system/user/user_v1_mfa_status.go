package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// MfaStatus 查看当前账号的二次验证状态。
func (c *ControllerV1) MfaStatus(ctx context.Context, _ *v1.MfaStatusReq) (*v1.MfaStatusRes, error) {
	status, err := c.accountMfaSvc.Status(ctx)
	if err != nil {
		return nil, err
	}
	return MapMfaStatus(status), nil
}
