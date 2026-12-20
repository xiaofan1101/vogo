package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
	"vogo/internal/model"
	"vogo/internal/service/accountsecurity"
)

func (c *ControllerV1) ManageSecurity(ctx context.Context, req *v1.ManageSecurityReq) (*v1.ManageSecurityRes, error) {
	err := accountsecurity.Apply(ctx, model.SecurityCommand{Member: true, IDs: req.Ids, Action: req.Action, OperatorCode: req.OperatorCode, Device: req.Device, From: req.From, Until: req.Until})
	return &v1.ManageSecurityRes{}, err
}
