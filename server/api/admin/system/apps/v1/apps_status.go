package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/apps/status" method:"post" tags:"API 管理" summary:"启用或停用应用"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Status string  `json:"status" v:"required|in:active,disabled#openapi.app_status_invalid|openapi.app_status_invalid"`
}

type StatusRes struct{}
