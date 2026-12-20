package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type RunReq struct {
	RequestId string `json:"requestId" v:"required|max-length:80#cron.request_id_required|cron.request_id_invalid"`
	g.Meta    `path:"/run" method:"post" tags:"定时任务管理" summary:"立即执行定时任务" transaction:"service"`
	Id        int64 `json:"id" v:"required#cron.task_id_required"`
}

type RunRes struct{}
