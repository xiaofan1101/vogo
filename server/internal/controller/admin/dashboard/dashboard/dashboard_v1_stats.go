package dashboard

import (
	"context"

	"vogo/api/admin/dashboard/dashboard/v1"
)

// Stats 获取 Dashboard 统计数据
func (c *ControllerV1) Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error) {
	output, err := c.dashboardSvc.GetStats(ctx)
	if err != nil {
		return nil, err
	}
	registerTrend := make([]v1.Trend, 0, len(output.RegisterTrend))
	for _, item := range output.RegisterTrend {
		registerTrend = append(registerTrend, v1.Trend{Date: item.Date, Count: item.Count})
	}
	activeTrend := make([]v1.Trend, 0, len(output.ActiveTrend))
	for _, item := range output.ActiveTrend {
		activeTrend = append(activeTrend, v1.Trend{Date: item.Date, Count: item.Count})
	}
	return &v1.StatsRes{
		Overview: v1.Overview{
			Scope:           output.Overview.Scope,
			TenantTotal:     output.Overview.TenantTotal,
			UserTotal:       output.Overview.UserTotal,
			OnlineCount:     output.Overview.OnlineCount,
			TodayLoginCount: output.Overview.TodayLoginCount,
		},
		RegisterTrend: registerTrend,
		ActiveTrend:   activeTrend,
	}, nil
}
