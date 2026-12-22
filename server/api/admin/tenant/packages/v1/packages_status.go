package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 套餐状态修改请求
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"套餐管理" summary:"修改套餐状态"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.package_required|common.batch_limit||tenant.package_id_too_long"`
	Status int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// StatusRes 套餐状态修改响应
type StatusRes struct{}
