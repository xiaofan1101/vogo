package v1

import "github.com/gogf/gf/v2/frame/g"

type ExecutionAgentListReq struct {
	g.Meta `path:"/agent/list" method:"get" tags:"执行中心" summary:"获取执行节点列表"`
}

type ExecutionAgentListRes struct {
	Items []DataIntegrationAgentItem `json:"items"`
	Total int                        `json:"total"`
}

type ExecutionAgentFieldListReq struct {
	g.Meta `path:"/agent-field/list" method:"get" tags:"执行中心" summary:"获取执行节点采集字段列表"`
	TaskId int64 `json:"taskId" v:"required#数据清洗任务ID不能为空"`
}

type ExecutionAgentFieldListRes struct {
	Items []DataIntegrationAgentFieldItem `json:"items"`
	Total int                             `json:"total"`
}

type ExecutionAgentTaskListReq struct {
	g.Meta  `path:"/agent-task/list" method:"get" tags:"执行中心" summary:"获取执行节点运行任务列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type ExecutionAgentTaskListRes struct {
	Items []DataIntegrationAgentTaskItem `json:"items"`
	Total int                            `json:"total"`
}

type ExecutionAgentShardListReq struct {
	g.Meta  `path:"/agent-shard/list" method:"get" tags:"执行中心" summary:"获取执行节点执行分片列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type ExecutionAgentShardListRes struct {
	Items []DataIntegrationAgentShardItem `json:"items"`
	Total int                             `json:"total"`
}
