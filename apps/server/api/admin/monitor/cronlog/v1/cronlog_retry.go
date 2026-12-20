package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RetryReq struct {
	g.Meta `path:"/log/retry" method:"post" tags:"定时任务管理" summary:"重试失败的定时任务" transaction:"service"`
	Id     int64 `json:"id" v:"required#cron.log_id_required"`
}

type RetryRes struct{}
