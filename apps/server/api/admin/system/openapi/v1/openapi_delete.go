package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/apis/delete" method:"post" tags:"API 管理" summary:"注销接口并撤销公开地址"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
