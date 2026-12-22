package contract

import (
	"context"

	"vogo/api/admin/commerce/contract/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.commerceSvc.ContractCreate(ctx, &model.CommerceContractCreateInput{
		OrderId: req.OrderId, Name: req.Name, AttachmentId: req.AttachmentId,
		AttachmentUrl: req.AttachmentUrl, Status: req.Status, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id}, nil
}
