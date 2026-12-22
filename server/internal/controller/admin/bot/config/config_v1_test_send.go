package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
	"vogo/internal/library/i18n"
)

func (c *ControllerV1) TestSend(ctx context.Context, req *v1.TestSendReq) (*v1.TestSendRes, error) {
	results, err := c.botSvc.Test(ctx, toolInput(req.Target))
	if err != nil {
		return nil, err
	}
	items := make([]v1.TestSendItem, 0, len(results))
	for _, result := range results {
		items = append(items, v1.TestSendItem{Name: result.Name, Status: result.Status, Reason: i18n.T(ctx, result.Reason.Key, result.Reason.Params)})
	}
	return &v1.TestSendRes{Items: items}, nil
}
