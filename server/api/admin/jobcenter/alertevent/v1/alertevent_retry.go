package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type RetryReq struct {
	g.Meta `path:"/alert-events/retry" method:"post" tags:"任务中心" summary:"重试失败告警投递"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type RetryRes = jobcenterapi.EmptyRes
