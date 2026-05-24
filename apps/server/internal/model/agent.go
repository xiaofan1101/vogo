package model

type AgentListInput struct {
	AgentId        string
	RegisterStatus string
	DispatchStatus string
	OnlineStatus   string
	Capability     string
}

type AgentListOutput struct {
	Items []AgentItem
	Total int
}

type AgentStatusInput struct {
	AgentId string
	Remark  string
}

type AgentDispatchInput struct {
	AgentId        string
	DispatchStatus string
	Remark         string
}

type AgentRejectInput struct {
	AgentId        string
	RegisterStatus string
	Remark         string
}

type AgentFieldListInput struct {
	TaskId int64
}

type AgentFieldListOutput struct {
	Items []AgentFieldItem
	Total int
}

type AgentItem struct {
	AgentId         string
	Hostname        string
	Version         string
	Capabilities    []string
	AgentIp         []string
	RegisterStatus  string
	DispatchStatus  string
	DispatchAllowed bool
	OnlineStatus    string
	Online          bool
	TotalSlots      int
	AvailableSlots  int
	LastSeenAt      string
	RegisteredAt    string
	ApprovedAt      string
	Remark          string
}

type AgentFieldItem struct {
	TaskId       int64
	FieldPath    string
	FieldType    string
	TypeStats    map[string]int64
	SampleValues []string
	Count        int64
	NullCount    int64
	AgentIds     []string
	FirstSeenAt  string
	LastSeenAt   string
}
