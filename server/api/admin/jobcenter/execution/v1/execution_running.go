package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type RunningReq struct {
	g.Meta `path:"/executions/running" method:"get" tags:"任务中心" summary:"Task Agent 节点的运行中任务"`
	jobcenterapi.PageParams
	NodeId  int64  `json:"nodeId,string" v:"required|min:1#recycle.record_id_invalid|recycle.record_id_invalid"`
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long" dc:"任务名称或执行 ID"`
	Status  string `json:"status" v:"in:dispatching,running,cancelling#common.status_invalid"`
}

type RunningRes struct {
	Items  []RunningItem `json:"items" dc:"先开始的在前"`
	Total  int           `json:"total" dc:"有权查看、符合筛选条件的总数"`
	Hidden int           `json:"hidden" dc:"数据范围外的数量，不受筛选影响"`
}

type RunningItem struct {
	Id          int64  `json:"id,string"`
	ExecutionId int64  `json:"executionId,string"`
	JobName     string `json:"jobName"`
	HandlerType string `json:"handlerType"`
	ShardIndex  int    `json:"shardIndex"`
	Status      string `json:"status"`
	StartedAt   string `json:"startedAt" dc:"开始执行的时间，还没开始时是分发时间"`
	DurationMs  int64  `json:"durationMs"`
}
