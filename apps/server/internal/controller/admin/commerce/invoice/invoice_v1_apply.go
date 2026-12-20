package invoice

import (
	"context"

	"vogo/api/admin/commerce/invoice/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Apply(ctx context.Context, req *v1.ApplyReq) (res *v1.ApplyRes, err error) {
	output, err := c.commerceSvc.InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{
		OrderId: req.OrderId, Title: req.Title, TaxNo: req.TaxNo, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ApplyRes{Id: output.Id}, nil
}
