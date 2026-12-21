package developer

import (
	"context"

	"vogo/api/api/developer/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Logs(ctx context.Context, req *v1.LogsReq) (*v1.LogsRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperCallLogs(ctx, caller, model.OpenAPICallLogListInput{Page: req.Page, PageSize: req.PageSize, From: req.From, To: req.To, AppId: req.AppId, Result: req.Result})
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.LogItem](out.Items)
	if err != nil {
		return nil, err
	}
	return &v1.LogsRes{Items: items, Total: out.Total, TotalCapped: out.TotalCapped}, nil
}
