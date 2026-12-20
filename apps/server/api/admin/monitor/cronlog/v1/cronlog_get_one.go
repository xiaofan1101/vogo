package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/log/detail" method:"get" tags:"定时任务管理" summary:"获取定时任务日志详情"`
	Id     int64 `json:"id" v:"required#cron.log_id_required"`
}

type GetOneRes struct {
	Item Item `json:"item"`
}
