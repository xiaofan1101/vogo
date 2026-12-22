package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/detail" method:"get" tags:"导出任务" summary:"获取异步导出任务详情"`
	Id     int64 `json:"id" v:"required#export.task_id_required"`
}

type GetOneRes struct {
	Item Item `json:"item"`
}
