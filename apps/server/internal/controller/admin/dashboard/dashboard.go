package dashboard

import (
	"context"

	v1 "vogo/api/admin/dashboard"
	"vogo/internal/service"
)

var Dashboard = cDashboard{}

type cDashboard struct{}

// GetStats 获取 Dashboard 统计数据
func (c *cDashboard) GetStats(ctx context.Context, req *v1.DashboardStatsReq) (res *v1.DashboardStatsRes, err error) {
	return service.Dashboard().GetStats(ctx)
}
