package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/environments/scripts" method:"get" tags:"任务中心" summary:"运行环境里可用的内置脚本"`
	EnvironmentId int64 `json:"environmentId,string" v:"required#job.environment_id_required"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
