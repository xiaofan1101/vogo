package v1

import "github.com/gogf/gf/v2/frame/g"

type EmptyRes struct{}

type TriggerReq struct {
	g.Meta    `path:"/job/trigger" method:"post" tags:"任务触发 API" summary:"使用租户任务凭证触发任务"`
	RequestId string         `json:"requestId" v:"required|length:1,64#job.request_id_required|job.request_id_too_long" dc:"请求幂等键，最多 64 个字符；同一任务重复提交相同的幂等键只创建一次执行"`
	Params    map[string]any `json:"params"`
}

type TriggerRes struct {
	ExecutionId int64 `json:"executionId,string"`
	Accepted    bool  `json:"accepted"`
}
