package dashboard

import (
	"context"

	v1 "vogo/api/admin/dashboard"
	dashboardservice "vogo/internal/service/dashboard"
)

var Dashboard = cDashboard{}

type cDashboard struct{}

// GetStats 获取 Dashboard 统计数据
func (c *cDashboard) GetStats(ctx context.Context, req *v1.DashboardStatsReq) (res *v1.DashboardStatsRes, err error) {
	output, err := dashboardservice.Dashboard().GetStats(ctx)
	if err != nil {
		return nil, err
	}
	registerTrend := make([]v1.DashboardTrend, 0, len(output.RegisterTrend))
	for _, item := range output.RegisterTrend {
		registerTrend = append(registerTrend, v1.DashboardTrend{Date: item.Date, Count: item.Count})
	}
	activeTrend := make([]v1.DashboardTrend, 0, len(output.ActiveTrend))
	for _, item := range output.ActiveTrend {
		activeTrend = append(activeTrend, v1.DashboardTrend{Date: item.Date, Count: item.Count})
	}
	return &v1.DashboardStatsRes{
		Overview: v1.DashboardOverview{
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
