package model

// MonitorRangeInput limits all observability queries to a supported time range.
type MonitorRangeInput struct {
	Range string
}

type MonitorOverviewOutput struct {
	Range   string
	Since   string
	Until   string
	Summary MonitorOverviewSummary
	// Hosts 是最近上报过样本的各节点最新的一条样本，按节点标识排序。
	Hosts []MonitorHostTrendItem
}

type MonitorOverviewSummary struct {
	RequestCount      int64
	ErrorRate         float64
	P95Ms             float64
	SlowCount         int64
	ActiveMemberCount int64
	OnlineAdminCount  int
	PendingTaskCount  int64
	FiringAlertCount  int64
	TelemetryDropped  uint64
}

type MonitorRequestTrendOutput struct {
	Range string
	Items []MonitorRequestTrendItem
}

type MonitorRequestTrendItem struct {
	At           string
	RequestCount int64
	ErrorCount   int64
	ErrorRate    float64
	AverageMs    float64
	P95Ms        float64
}

type MonitorModuleOutput struct {
	Items []MonitorModuleItem
}

type MonitorModuleItem struct {
	Module       string
	RequestCount int64
	ErrorCount   int64
	ErrorRate    float64
	AverageMs    float64
	P95Ms        float64
}

type MonitorSlowRouteOutput struct {
	Items []MonitorSlowRouteItem
}

type MonitorSlowRouteItem struct {
	Method       string
	Route        string
	RequestCount int64
	SlowCount    int64
	AverageMs    float64
	MaximumMs    int64
	P95Ms        float64
}

type MonitorHostTrendOutput struct {
	Range string
	Items []MonitorHostTrendItem
}

type MonitorHostTrendItem struct {
	At                string
	InstanceId        string
	Available         bool
	CpuPercent        float64
	MemoryPercent     float64
	DiskPercent       float64
	ProcessCpuPercent float64
	ProcessMemory     int64
	DatabaseAvailable bool
	RedisAvailable    bool
	Message           string
}

// MonitorNodeMetricsInput 指定一台 Server 节点和时间范围：节点号会被别的机器复用，同一台机器上又可能有几个进程，要和主机名一起认。
type MonitorNodeMetricsInput struct {
	NodeId   int64
	Hostname string
	Range    string
}

type MonitorNodeMetricsOutput struct {
	Range string
	// Latest 是最近一条样本，还没有样本时为空。
	Latest *MonitorNodeSample
	Items  []MonitorNodeTrendPoint
}

type MonitorNodeSample struct {
	At                string
	Available         bool
	CpuPercent        float64
	MemoryTotal       int64
	MemoryUsed        int64
	MemoryPercent     float64
	DiskTotal         int64
	DiskUsed          int64
	DiskPercent       float64
	ProcessCpuPercent float64
	ProcessMemory     int64
	Goroutines        int
	DatabaseAvailable bool
	RedisAvailable    bool
	Message           string
}

// MonitorNodeTrendPoint 是一个时间段里采集完整的样本的峰值；这一段没有完整的样本时各项为空。
type MonitorNodeTrendPoint struct {
	At                string
	CpuPercent        *float64
	MemoryPercent     *float64
	DiskPercent       *float64
	ProcessCpuPercent *float64
	ProcessMemory     *int64
	Goroutines        *int
}

type HostInfo struct {
	Available            bool
	CpuPercent           float64
	MemoryTotal          uint64
	MemoryUsed           uint64
	MemoryPercent        float64
	DiskTotal            uint64
	DiskUsed             uint64
	DiskFree             uint64
	DiskPercent          float64
	NetworkReceivedBytes uint64
	NetworkSentBytes     uint64
	Uptime               uint64
	Message              string
}

type ProcessInfo struct {
	Available   bool
	CpuPercent  float64
	MemoryBytes uint64
	HeapAlloc   uint64
	HeapSys     uint64
	Goroutines  int
	NumGC       uint32
	Uptime      int64
	Message     string
}

type MonitorAlertRuleListInput struct {
	Page     int
	PageSize int
	Status   int
	Metric   string
	Name     string
}

type MonitorAlertRuleCreateInput struct {
	Name            string
	Metric          string
	Comparator      string
	Threshold       float64
	WindowMinutes   int
	ConsecutiveHits int
	CooldownSeconds int
	Channels        []string
	Receivers       []string
	BotIds          []int64
	BotUserIds      []int64
	SilencedUntil   string
	Status          int
	Remark          string
}

type MonitorAlertRuleUpdateInput struct {
	Id int64
	MonitorAlertRuleCreateInput
	// KeepReceivers 为 true 时沿用规则现有的接收人，忽略 Receivers。
	KeepReceivers bool
}

type MonitorAlertRuleItem struct {
	AuditInfo
	Id              int64
	Name            string
	Metric          string
	Comparator      string
	Threshold       float64
	WindowMinutes   int
	ConsecutiveHits int
	CooldownSeconds int
	Channels        []string
	Receivers       []string
	BotIds          []int64
	BotUserIds      []int64
	SilencedUntil   string
	Status          int
	Remark          string
}

type MonitorAlertRuleListOutput struct {
	Items []MonitorAlertRuleItem
	Total int
}

type MonitorAlertIncidentListInput struct {
	Page     int
	PageSize int
	Status   string
	Metric   string
	RuleId   int64
}

type MonitorAlertIncidentItem struct {
	Id              int64
	RuleId          int64
	RuleName        string
	Metric          string
	Status          string
	CurrentValue    float64
	ThresholdValue  float64
	StartedAt       string
	LastSeenAt      string
	AcknowledgedBy  int64
	AcknowledgedAt  string
	ResolvedBy      int64
	ResolvedAt      string
	OccurrenceCount int
	Summary         string
	CreatedAt       string
	UpdatedAt       string
	Deliveries      []MonitorAlertDeliveryItem
}

type MonitorAlertDeliveryItem struct {
	Id             int64
	Kind           string
	Channel        string
	ReceiverMasked string
	Status         string
	RetryCount     int
	ScheduledAt    string
	SentAt         string
	Error          string
}

type MonitorAlertIncidentListOutput struct {
	Items       []MonitorAlertIncidentItem
	Total       int
	TotalCapped bool
}
