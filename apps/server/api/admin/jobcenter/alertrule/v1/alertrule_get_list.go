package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type GetListReq struct {
	g.Meta `path:"/alert-rules" method:"get" tags:"任务中心" summary:"告警规则列表"`
	jobcenterapi.PageParams
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	JobId   int64  `json:"jobId,string"`
	Status  string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
