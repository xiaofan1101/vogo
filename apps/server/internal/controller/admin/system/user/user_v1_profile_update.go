package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/model"
	"vogo/internal/service/system/protection"
)

func (c *ControllerV1) ProfileUpdate(ctx context.Context, req *v1.ProfileUpdateReq) (*v1.ProfileUpdateRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err := c.userSvc.UpdateCurrentProfile(ctx, model.UpdateCurrentUserProfileInput{
		RealName: req.RealName,
		Email:    req.Email,
		Phone:    req.Phone,
		Gender:   req.Gender,
	})
	return &v1.ProfileUpdateRes{}, err
}
