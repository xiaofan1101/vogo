package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
	"vogo/internal/service/accountsecurity"
)

func (c *ControllerV1) ResetPassword(ctx context.Context, req *v1.ResetPasswordReq) (res *v1.ResetPasswordRes, err error) {
	err = c.memberSvc.ResetPassword(ctx, req.Id, req.Password)
	if err == nil {
		accountsecurity.RecordCompleted(ctx, true, "reset-password", req.Id)
	}
	return &v1.ResetPasswordRes{}, err
}
