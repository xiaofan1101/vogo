package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 删除生成配置
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"代码生成" summary:"删除生成配置"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#devtool.delete_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
