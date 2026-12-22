package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 岗位删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"岗位管理" summary:"删除岗位"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#post.delete_ids_required|common.batch_limit"`
}

// DeleteRes 岗位删除响应
type DeleteRes struct{}
