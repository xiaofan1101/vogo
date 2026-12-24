package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/doc/category/status" method:"post" tags:"文档管理" summary:"修改文档分类状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.category_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes struct{}
