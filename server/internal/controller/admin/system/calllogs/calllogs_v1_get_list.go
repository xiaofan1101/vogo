package calllogs

import (
	"context"

	"vogo/api/admin/system/calllogs/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(pgmodel.WithCappedListTotal(ctx), req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	out, err := c.openAPIManagementSvc.CallLogs(ctx, model.OpenAPICallLogListInput{
		Page: req.Page, PageSize: req.PageSize, From: req.From, To: req.To, AppId: req.AppId, ApiCode: req.ApiCode,
		Result: req.Result, Reason: req.Reason, ClientIP: req.ClientIp, TraceId: req.TraceId,
	})
	if err != nil {
		return nil, err
	}
	items, err := adminsystemctrl.OpenAPIListItems[v1.Item](out.Items)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: items, Total: out.Total, TotalCapped: out.TotalCapped}, nil
}
