package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 部门删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"部门管理" summary:"删除部门"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dept.delete_ids_required|common.batch_limit"`
}

// DeleteRes 部门删除响应
type DeleteRes struct{}
