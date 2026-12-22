package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/app-tokens/delete" method:"post" tags:"API 管理" summary:"撤销并删除 API Token"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
