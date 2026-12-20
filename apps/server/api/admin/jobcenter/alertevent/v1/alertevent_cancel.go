package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type CancelReq struct {
	g.Meta      `path:"/alert-events/cancel" method:"post" tags:"任务中心" summary:"取消待发送的告警投递"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消等待中的记录，多条时强制开启"`
}

type CancelRes = jobcenterapi.EmptyRes
