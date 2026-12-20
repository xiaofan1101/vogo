package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 租户状态修改请求
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"租户管理" summary:"修改租户状态"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Status int    `json:"status" v:"required|in:1,2,3,4#common.status_required|common.status_invalid"`
}

// StatusRes 租户状态修改响应
type StatusRes struct{}
