package contract

import (
	"context"

	"vogo/api/admin/commerce/contract/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	output, err := c.commerceSvc.ContractUpdate(ctx, &model.CommerceContractUpdateInput{Id: req.Id, CommerceContractCreateInput: model.CommerceContractCreateInput{OrderId: req.OrderId, Name: req.Name, AttachmentId: req.AttachmentId, AttachmentUrl: req.AttachmentUrl, Status: req.Status, Remark: req.Remark}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: output.Id}, nil
}
