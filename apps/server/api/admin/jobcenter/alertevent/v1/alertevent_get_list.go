package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type GetListReq struct {
	g.Meta `path:"/alert-events" method:"get" tags:"任务中心" summary:"告警投递记录列表"`
	jobcenterapi.PageParams
	RuleId      int64  `json:"ruleId,string"`
	JobId       int64  `json:"jobId,string"`
	ExecutionId int64  `json:"executionId,string"`
	Channel     string `json:"channel" v:"in:inbox,email,webhook#job.alert_channel_invalid"`
	Status      string `json:"status" v:"in:queued,sending,sent,failed,cancelled#common.status_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
