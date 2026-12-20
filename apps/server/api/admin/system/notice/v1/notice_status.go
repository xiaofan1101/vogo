package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 通知公告状态修改请求
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"通知中心-发布通知" summary:"修改通知公告状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit" dc:"启用仅限单条，停用可批量操作"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// StatusRes 通知公告状态修改响应
type StatusRes struct{}
