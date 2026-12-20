package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type UpdateReq struct {
	g.Meta `path:"/jobs/update" method:"post" tags:"任务中心" summary:"修改任务"`
	Fields
	Id int64 `json:"id,string" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes = jobcenterapi.IdRes
