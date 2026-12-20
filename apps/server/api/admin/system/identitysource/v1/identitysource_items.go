package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ItemsReq struct {
	g.Meta `path:"/identity-source/items" method:"get" tags:"身份源" summary:"同步变更预览明细"`
	Query
}

type ItemsRes struct {
	Items []SyncItem `json:"items"`
	Total int        `json:"total"`
}
