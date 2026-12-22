package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type StatusReq struct {
	g.Meta  `path:"/alert-rules/status" method:"post" tags:"任务中心" summary:"启停告警规则"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#job.alert_rule_select_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type StatusRes = jobcenterapi.EmptyRes
