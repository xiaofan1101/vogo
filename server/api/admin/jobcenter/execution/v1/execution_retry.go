package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RetryReq struct {
	g.Meta `path:"/executions/retry" method:"post" tags:"任务中心" summary:"重试执行"`
	Id     int64  `json:"id,string" v:"required#job.execution_id_required"`
	Reason string `json:"reason" v:"max-length:500#job.retry_reason_too_long" dc:"写入新执行的触发参数"`
}

type RetryRes struct {
	Reused      bool  `json:"reused" dc:"同一请求已创建执行，本次返回已有记录"`
	ExecutionId int64 `json:"executionId,string"`
}
