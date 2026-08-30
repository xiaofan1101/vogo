package v1

import "github.com/gogf/gf/v2/frame/g"

type HealthReq struct {
	g.Meta `path:"/health" method:"get" tags:"系统" summary:"健康检查"`
}

type HealthRes struct {
	Status string `json:"status"`
}
