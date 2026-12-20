package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type GetListReq struct {
	g.Meta `path:"/executions" method:"get" tags:"任务中心" summary:"执行记录列表"`
	jobcenterapi.PageParams
	JobId       int64  `json:"jobId,string"`
	Status      string `json:"status" v:"in:queued,dispatching,running,succeeded,failed,timed_out,cancelling,cancelled,skipped#common.status_invalid"`
	TriggerType string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,manual,api,parent,retry#job.trigger_type_invalid"`
	StartedFrom string `json:"startedFrom" v:"max-length:40#common.created_from_invalid"`
	StartedTo   string `json:"startedTo" v:"max-length:40#common.created_to_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
