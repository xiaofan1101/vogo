package operlog

import (
	"context"

	"vogo/api/admin/monitor/operlog/v1"
)

// TenantActivities 获取租户最近操作
func (c *ControllerV1) TenantActivities(ctx context.Context, req *v1.TenantActivitiesReq) (res *v1.TenantActivitiesRes, err error) {
	activities, err := c.operLogSvc.TenantActivities(ctx, req.TenantId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantActivityItem, 0, len(activities))
	for _, item := range activities {
		items = append(items, v1.TenantActivityItem{Id: item.Id, TargetType: item.TargetType, Action: item.Action, Username: item.Username, CreatedAt: item.CreatedAt})
	}
	return &v1.TenantActivitiesRes{Items: items}, nil
}
