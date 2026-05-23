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

type AgentTaskListInput struct {
	AgentId string
	TaskId  int64
}

type AgentTaskListOutput struct {
	Items []AgentTaskItem
	Total int
}

type AgentShardListInput struct {
	AgentId string
	TaskId  int64
}

type AgentShardListOutput struct {
	Items []AgentShardItem
	Total int
}

type AgentItem struct {
	AgentId                string
	Hostname               string
	Version                string
	Capabilities           []string
	CertificateFingerprint string
	RegisterStatus         string
	DispatchStatus         string
	DispatchAllowed        bool
	OnlineStatus           string
	Online                 bool
	TotalSlots             int
	AvailableSlots         int
	LastSeenAt             string
	RegisteredAt           string
	ApprovedAt             string
	Remark                 string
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

type AgentTaskItem struct {
	TenantId      string
	AgentId       string
	TaskId        int64
	TaskCode      string
	SourceType    string
	Status        string
	ShardCount    int
	ConfigVersion int64
	ReadTps       float64
	CleanTps      float64
	OutputTps     float64
	LastSeenAt    string
}

type AgentShardItem struct {
	TenantId      string
	AgentId       string
	TaskId        int64
	ShardKey      string
	Status        string
	ConfigVersion int64
	Checkpoint    string
	LastSeenAt    string
}

type AgentEnrollInput struct {
	AgentId      string
	Hostname     string
	Capabilities []string
	EnrollToken  string
	CsrPem       string
}

type AgentEnrollOutput struct {
	AgentId          string
	CertificatePem   string
	CaCertificatePem string
	Fingerprint      string
	DispatchAllowed  bool
	Capabilities     []string
	AllowedIpCidrs   []string
}
