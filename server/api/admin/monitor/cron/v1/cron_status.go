package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 定时任务状态修改请求
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"定时任务管理" summary:"修改定时任务状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#cron.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// StatusRes 定时任务状态修改响应
type StatusRes struct{}
