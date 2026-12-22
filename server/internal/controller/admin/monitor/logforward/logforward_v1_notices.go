package logforward

import (
	"context"

	"vogo/api/admin/monitor/logforward/v1"
)

// Notices 获取已通知的租户
func (c *ControllerV1) Notices(ctx context.Context, req *v1.NoticesReq) (*v1.NoticesRes, error) {
	notices, err := c.logForwardSvc.Notices(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.NoticeItem, 0, len(notices))
	for _, notice := range notices {
		items = append(items, v1.NoticeItem{TenantId: notice.TenantId, Username: notice.Username, Kind: notice.Kind, SentAt: notice.SentAt})
	}
	return &v1.NoticesRes{Items: items}, nil
}
