package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PointsLogsReq struct {
	g.Meta `path:"/member/points/logs" method:"get" tags:"会员中心" summary:"获取积分流水" auth:"memberSession"`
	PageParams
}

type PointsLogsRes struct {
	Items []PointsLogItem `json:"items"`
	Total int             `json:"total"`
}
