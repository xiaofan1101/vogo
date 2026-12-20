package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TriggerReq struct {
	g.Meta    `path:"/jobs/trigger" method:"post" tags:"任务中心" summary:"手动触发任务"`
	Id        int64          `json:"id,string" v:"required#job.job_id_required"`
	RequestId string         `json:"requestId" v:"max-length:64#job.request_id_too_long"`
	Params    map[string]any `json:"params"`
}

type TriggerRes struct {
	ExecutionId int64 `json:"executionId,string"`
}
