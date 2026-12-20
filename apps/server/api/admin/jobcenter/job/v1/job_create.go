package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/jobs/create" method:"post" tags:"任务中心" summary:"新增任务"`
	Fields
}

type CreateRes = jobcenterapi.IdRes
