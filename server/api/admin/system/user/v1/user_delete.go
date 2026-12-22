package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 用户删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"用户管理" summary:"删除用户" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.delete_ids_required|common.batch_limit"`
}

// DeleteRes 用户删除响应
type DeleteRes struct{}
