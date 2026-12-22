package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/list" method:"get" tags:"告警机器人" summary:"查询本租户的告警机器人，不返回密钥；最多 50 条，不分页"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
