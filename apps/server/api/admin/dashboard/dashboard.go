package dashboard

import "github.com/gogf/gf/v2/frame/g"

// DashboardStatsReq Dashboard 统计数据请求
type DashboardStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"Dashboard" summary:"获取 Dashboard 统计数据" transaction:"service"`
}

// DashboardStatsRes Dashboard 统计数据响应
type DashboardStatsRes struct {
	Overview      DashboardOverview `json:"overview"`
	RegisterTrend []DashboardTrend  `json:"registerTrend"`
	ActiveTrend   []DashboardTrend  `json:"activeTrend"`
}

// DashboardOverview 概览统计
type DashboardOverview struct {
	Scope           string `json:"scope"`
	TenantTotal     *int   `json:"tenantTotal,omitempty"`
	UserTotal       int    `json:"userTotal"`
	OnlineCount     int    `json:"onlineCount"`
	TodayLoginCount int    `json:"todayLoginCount"`
}

// DashboardTrend 趋势数据
type DashboardTrend struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}
