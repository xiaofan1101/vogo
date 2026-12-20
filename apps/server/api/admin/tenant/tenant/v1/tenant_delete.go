package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"租户管理" summary:"删除租户" transaction:"service"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.delete_selection_required|common.batch_limit||common.tenant_id_too_long"`
}

// DeleteRes 租户删除响应
type DeleteRes struct{}
