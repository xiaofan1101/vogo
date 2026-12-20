package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/model"
)

// MfaDisable 关闭二次验证。
func (c *ControllerV1) MfaDisable(ctx context.Context, req *v1.MfaDisableReq) (*v1.MfaDisableRes, error) {
	if err := c.accountMfaSvc.Disable(ctx, model.AccountMfaDisableInput{Password: req.Password, Code: req.Code}); err != nil {
		return nil, err
	}
	return &v1.MfaDisableRes{}, nil
}
