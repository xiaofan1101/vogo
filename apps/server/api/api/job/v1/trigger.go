package v1

import "github.com/gogf/gf/v2/frame/g"

type EmptyRes struct{}

type TriggerReq struct {
	g.Meta    `path:"/job/v1/trigger" method:"post" tags:"任务触发 API" summary:"使用租户任务凭证触发任务"`
	RequestId string         `json:"requestId" v:"required|length:1,128#请求幂等键不能为空|请求幂等键不能超过128个字符"`
	Params    map[string]any `json:"params"`
}

type TriggerRes struct {
	ExecutionId int64 `json:"executionId,string"`
	Accepted    bool  `json:"accepted"`
}
