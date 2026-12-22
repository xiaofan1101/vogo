package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 用户状态修改请求
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"用户管理" summary:"修改用户状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// StatusRes 用户状态修改响应
type StatusRes struct{}
