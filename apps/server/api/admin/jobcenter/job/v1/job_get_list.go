package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type GetListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/jobs" method:"get" tags:"任务中心" summary:"任务列表"`
	jobcenterapi.PageParams
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
	TriggerType   string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,none#job.schedule_type_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
