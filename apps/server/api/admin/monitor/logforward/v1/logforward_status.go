package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 启用或停用外发目标。
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"日志外发" summary:"启用或停用日志外发目标"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`

	Enabled bool `json:"enabled"`
}

type StatusRes struct{}
