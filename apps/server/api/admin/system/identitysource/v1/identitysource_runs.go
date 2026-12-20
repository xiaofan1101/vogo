package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RunsReq struct {
	g.Meta `path:"/identity-source/runs" method:"get" tags:"身份源" summary:"同步记录"`
	Query
}

type RunsRes struct {
	Items []SyncRun `json:"items"`
	Total int       `json:"total"`
}
