package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type DeleteReq struct {
	g.Meta `path:"/jobs/delete" method:"post" tags:"任务中心" summary:"删除任务"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#job.job_select_required|common.batch_limit"`
}

type DeleteRes = jobcenterapi.EmptyRes
