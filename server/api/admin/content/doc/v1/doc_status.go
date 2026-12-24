package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/doc/status" method:"post" tags:"文档管理" summary:"修改文档状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"in:0,1,2#common.status_invalid"`
}

type StatusRes struct{}
