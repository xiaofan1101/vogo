package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type CancelReq struct {
	g.Meta `path:"/executions/cancel" method:"post" tags:"任务中心" summary:"取消执行"`
	Id     int64  `json:"id,string" v:"required#job.execution_id_required"`
	Reason string `json:"reason" v:"max-length:500#job.cancel_reason_too_long" dc:"写入执行及其未结束的分片、尝试的错误信息"`
}

type CancelRes = jobcenterapi.EmptyRes
