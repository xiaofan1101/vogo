package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type NodeItem struct {
	AuditInfo
	Id                     int64             `json:"id,string"`
	EnvironmentId          int64             `json:"environmentId,string"`
	EnvironmentCode        string            `json:"environmentCode"`
	EnvironmentName        string            `json:"environmentName"`
	AgentType              string            `json:"agentType"`
	MachineId              string            `json:"machineId"`
	AgentId                string            `json:"agentId"`
	Name                   string            `json:"name"`
	Hostname               string            `json:"hostname"`
	Ip                     string            `json:"ip"`
	Version                string            `json:"version"`
	Os                     string            `json:"os"`
	Arch                   string            `json:"arch"`
	Labels                 map[string]string `json:"labels"`
	Capabilities           []string          `json:"capabilities"`
	TotalSlots             int               `json:"totalSlots"`
	AvailableSlots         int               `json:"availableSlots"`
	ConfigRevision         int64             `json:"configRevision,string"`
	Status                 string            `json:"status"`
	RegisteredAt           string            `json:"registeredAt"`
	LastSeenAt             string            `json:"lastSeenAt"`
	CredentialExpiresAt    string            `json:"credentialExpiresAt"`
	CertificateFingerprint string            `json:"certificateFingerprint"`
}

type NodeListReq struct {
	g.Meta `path:"/nodes" method:"get" tags:"Agent 管理" summary:"Agent 节点列表"`
	PageReq
	Keyword       string `json:"keyword" v:"max-length:100#搜索关键字不能超过100个字符"`
	EnvironmentId int64  `json:"environmentId,string"`
	AgentType     string `json:"agentType" v:"in:task"`
	Status        string `json:"status" v:"in:pending,online,offline,draining,disabled,revoked"`
}
type NodeListRes struct {
	Items []NodeItem `json:"items"`
	Total int        `json:"total"`
}

type NodeStatusReq struct {
	g.Meta  `path:"/nodes/status" method:"post" tags:"Agent 管理" summary:"启停 Agent 节点" transaction:"service"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#请选择 Agent 节点|单次批量操作最多支持100项"`
	Enabled bool    `json:"enabled"`
}
type NodeStatusRes struct{}
type NodeApproveReq struct {
	g.Meta `path:"/nodes/approve" method:"post" tags:"Agent 管理" summary:"批准待审核 Agent 节点"`
	Id     int64 `json:"id,string" v:"required#Agent 节点 ID 不能为空"`
}
type NodeApproveRes struct{}
type NodeDrainReq struct {
	g.Meta   `path:"/nodes/drain" method:"post" tags:"Agent 管理" summary:"排空或恢复 Agent 节点"`
	Id       int64 `json:"id,string" v:"required#Agent 节点 ID 不能为空"`
	Draining bool  `json:"draining"`
}
type NodeDrainRes struct{}
type NodeDeleteReq struct {
	g.Meta `path:"/nodes/delete" method:"post" tags:"Agent 管理" summary:"删除 Agent 节点" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择 Agent 节点|单次批量操作最多支持100项"`
}
type NodeDeleteRes struct{}
