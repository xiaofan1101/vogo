package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/alert-rules/create" method:"post" tags:"任务中心" summary:"新增告警规则"`
	Fields
}

type CreateRes = jobcenterapi.IdRes
