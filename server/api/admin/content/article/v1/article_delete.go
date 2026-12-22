package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/article/delete" method:"post" tags:"文章管理" summary:"删除文章"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#content.delete_articles_required|common.batch_limit"`
}

type DeleteRes struct{}
