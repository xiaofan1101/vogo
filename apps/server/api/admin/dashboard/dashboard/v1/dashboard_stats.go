package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatsReq Dashboard 统计数据请求
type StatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"Dashboard" summary:"获取 Dashboard 统计数据" transaction:"service"`
}

// StatsRes Dashboard 统计数据响应
type StatsRes struct {
	Overview      Overview `json:"overview"`
	RegisterTrend []Trend  `json:"registerTrend"`
	ActiveTrend   []Trend  `json:"activeTrend"`
}
