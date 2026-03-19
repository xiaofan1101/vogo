package v1

import "github.com/gogf/gf/v2/frame/g"

// DashboardStatsReq Dashboard 统计数据请求
type DashboardStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"Dashboard" summary:"获取 Dashboard 统计数据"`
}

// DashboardStatsRes Dashboard 统计数据响应
type DashboardStatsRes struct {
	Overview   DashboardOverview `json:"overview"`
	LoginTrend []DashboardTrend  `json:"loginTrend"`
	OperTrend  []DashboardTrend  `json:"operTrend"`
}

// DashboardOverview 概览统计
type DashboardOverview struct {
	TenantTotal     int `json:"tenantTotal"`
	UserTotal       int `json:"userTotal"`
	OnlineCount     int `json:"onlineCount"`
	TodayLoginCount int `json:"todayLoginCount"`
	TodayOperCount  int `json:"todayOperCount"`
}

// DashboardTrend 趋势数据
type DashboardTrend struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}
