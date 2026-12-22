package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// Backlog 获取日志外发积压
func (c *ControllerV1) Backlog(ctx context.Context, req *v1.BacklogReq) (*v1.BacklogRes, error) {
	backlog, err := c.logForwardSvc.Backlog(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.BacklogItem, 0, len(backlog))
	for _, item := range backlog {
		items = append(items, v1.BacklogItem{TenantId: item.TenantID, LogType: item.LogType, Count: item.Count, Capped: item.Capped})
	}
	return &v1.BacklogRes{Items: items}, nil
}
