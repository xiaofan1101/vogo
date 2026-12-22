package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

func (c *ControllerV1) VerifyContact(ctx context.Context, req *v1.VerifyContactReq) (*v1.VerifyContactRes, error) {
	return &v1.VerifyContactRes{}, accountsecurity.ConfirmContact(ctx, req.Channel, req.Code, req.Password)
}
