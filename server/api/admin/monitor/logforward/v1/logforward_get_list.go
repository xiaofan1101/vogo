package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 外发目标列表：平台租户看到平台目标，其他租户看到本租户的目标。
type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"日志外发" summary:"获取日志外发目标列表"`
}

type GetListRes struct {
	Items []TargetItem `json:"items"`
}
