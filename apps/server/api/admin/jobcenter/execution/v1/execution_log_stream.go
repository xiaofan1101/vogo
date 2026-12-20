package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type LogStreamReq struct {
	g.Meta      `path:"/executions/logs/stream" method:"get" tags:"任务中心" summary:"订阅执行日志和状态变化" transaction:"service"`
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
}

type LogStreamRes struct{}
