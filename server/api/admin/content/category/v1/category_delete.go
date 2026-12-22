package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/doc/category/delete" method:"post" tags:"文档中心" summary:"删除文档分类"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.delete_categories_required|common.batch_limit"`
}

type DeleteRes struct{}
