package contract

import (
	"context"

	"vogo/api/admin/commerce/contract/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	output, err := c.commerceSvc.ContractStatus(ctx, &model.CommerceContractStatusInput{
		Id: req.Id, Status: req.Status, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.StatusRes{Id: output.Id, Status: output.Status}, nil
}
