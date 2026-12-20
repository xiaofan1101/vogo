package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 套餐删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"套餐管理" summary:"删除套餐"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.package_delete_selection_required|common.batch_limit||tenant.package_id_too_long"`
}

// DeleteRes 套餐删除响应
type DeleteRes struct{}
