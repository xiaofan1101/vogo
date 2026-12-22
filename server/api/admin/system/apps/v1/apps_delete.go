package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/apps/delete" method:"post" tags:"API 管理" summary:"删除应用并撤销它的全部 Token"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
