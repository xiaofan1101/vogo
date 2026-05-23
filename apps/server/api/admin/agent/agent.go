package agent

import "github.com/gogf/gf/v2/frame/g"

type AgentListReq struct {
	g.Meta         `path:"/list" method:"get" tags:"Agent管理" summary:"获取 Agent 节点列表"`
	AgentId        string `json:"agentId"`
	RegisterStatus string `json:"registerStatus"`
	DispatchStatus string `json:"dispatchStatus"`
	OnlineStatus   string `json:"onlineStatus"`
	Capability     string `json:"capability"`
}

type AgentListRes struct {
	Items []DataIntegrationAgentItem `json:"items"`
	Total int                        `json:"total"`
}

type DataIntegrationAgentItem struct {
	AgentId                string   `json:"agentId"`
	Hostname               string   `json:"hostname"`
	Version                string   `json:"version"`
	Capabilities           []string `json:"capabilities"`
	CertificateFingerprint string   `json:"certificateFingerprint"`
	RegisterStatus         string   `json:"registerStatus"`
	DispatchStatus         string   `json:"dispatchStatus"`
	DispatchAllowed        bool     `json:"dispatchAllowed"`
	OnlineStatus           string   `json:"onlineStatus"`
	Online                 bool     `json:"online"`
	TotalSlots             int      `json:"totalSlots"`
	AvailableSlots         int      `json:"availableSlots"`
	LastSeenAt             string   `json:"lastSeenAt"`
	RegisteredAt           string   `json:"registeredAt"`
	ApprovedAt             string   `json:"approvedAt"`
	Remark                 string   `json:"remark"`
}

type AgentApproveReq struct {
	g.Meta  `path:"/approve" method:"post" tags:"Agent管理" summary:"批准 Agent 注册并允许调度"`
	AgentId string `json:"agentId" v:"required#Agent ID不能为空"`
	Remark  string `json:"remark"`
}

type AgentApproveRes struct{}

type AgentDispatchReq struct {
	g.Meta         `path:"/dispatch" method:"post" tags:"Agent管理" summary:"设置 Agent 调度状态"`
	AgentId        string `json:"agentId" v:"required#Agent ID不能为空"`
	DispatchStatus string `json:"dispatchStatus" v:"required|in:enabled,disabled#调度状态不能为空|调度状态只能是enabled或disabled"`
	Remark         string `json:"remark"`
}

type AgentDispatchRes struct{}

type AgentRejectReq struct {
	g.Meta         `path:"/reject" method:"post" tags:"Agent管理" summary:"拒绝或吊销 Agent"`
	AgentId        string `json:"agentId" v:"required#Agent ID不能为空"`
	RegisterStatus string `json:"registerStatus" v:"required|in:rejected,revoked#注册状态不能为空|注册状态只能是rejected或revoked"`
	Remark         string `json:"remark"`
}

type AgentRejectRes struct{}

type AgentFieldListReq struct {
	g.Meta `path:"/field/list" method:"get" tags:"Agent管理" summary:"获取 Agent 采集字段列表"`
	TaskId int64 `json:"taskId" v:"required#数据清洗任务ID不能为空"`
}

type AgentFieldListRes struct {
	Items []DataIntegrationAgentFieldItem `json:"items"`
	Total int                             `json:"total"`
}

type DataIntegrationAgentFieldItem struct {
	TaskId       int64            `json:"taskId,string"`
	FieldPath    string           `json:"fieldPath"`
	FieldType    string           `json:"fieldType"`
	TypeStats    map[string]int64 `json:"typeStats"`
	SampleValues []string         `json:"sampleValues"`
	Count        int64            `json:"count"`
	NullCount    int64            `json:"nullCount"`
	AgentIds     []string         `json:"agentIds"`
	FirstSeenAt  string           `json:"firstSeenAt"`
	LastSeenAt   string           `json:"lastSeenAt"`
}

type AgentTaskListReq struct {
	g.Meta  `path:"/task/list" method:"get" tags:"Agent管理" summary:"获取 Agent 运行任务列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type AgentTaskListRes struct {
	Items []DataIntegrationAgentTaskItem `json:"items"`
	Total int                            `json:"total"`
}

type DataIntegrationAgentTaskItem struct {
	TenantId      string  `json:"tenantId"`
	AgentId       string  `json:"agentId"`
	TaskId        int64   `json:"taskId,string"`
	TaskCode      string  `json:"taskCode"`
	SourceType    string  `json:"sourceType"`
	Status        string  `json:"status"`
	ShardCount    int     `json:"shardCount"`
	ConfigVersion int64   `json:"configVersion"`
	ReadTps       float64 `json:"readTps"`
	CleanTps      float64 `json:"cleanTps"`
	OutputTps     float64 `json:"outputTps"`
	LastSeenAt    string  `json:"lastSeenAt"`
}

type AgentShardListReq struct {
	g.Meta  `path:"/shard/list" method:"get" tags:"Agent管理" summary:"获取 Agent 执行分片列表"`
	AgentId string `json:"agentId"`
	TaskId  int64  `json:"taskId"`
}

type AgentShardListRes struct {
	Items []DataIntegrationAgentShardItem `json:"items"`
	Total int                             `json:"total"`
}

type DataIntegrationAgentShardItem struct {
	TenantId      string `json:"tenantId"`
	AgentId       string `json:"agentId"`
	TaskId        int64  `json:"taskId,string"`
	ShardKey      string `json:"shardKey"`
	Status        string `json:"status"`
	ConfigVersion int64  `json:"configVersion"`
	Checkpoint    string `json:"checkpoint"`
	LastSeenAt    string `json:"lastSeenAt"`
}
