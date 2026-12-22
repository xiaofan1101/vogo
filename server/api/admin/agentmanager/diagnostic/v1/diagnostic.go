package v1

type Item struct {
	Id                 int64          `json:"id,string"`
	EnvironmentId      int64          `json:"environmentId,string"`
	EnvironmentName    string         `json:"environmentName"`
	NodeId             int64          `json:"nodeId,string"`
	AgentId            string         `json:"agentId"`
	AgentName          string         `json:"agentName"`
	AgentType          string         `json:"agentType"`
	CollectedAt        string         `json:"collectedAt"`
	CpuPercent         *float64       `json:"cpuPercent"`
	MemoryBytes        *int64         `json:"memoryBytes,string"`
	HeapBytes          int64          `json:"heapBytes,string"`
	DiskFreeBytes      *int64         `json:"diskFreeBytes,string"`
	Goroutines         int            `json:"goroutines"`
	GcPauseNs          int64          `json:"gcPauseNs,string"`
	OpenFds            *int           `json:"openFds"`
	RunningTasks       int            `json:"runningTasks"`
	QueueDepth         int            `json:"queueDepth"`
	SpoolBytes         int64          `json:"spoolBytes,string"`
	OutboxItems        int            `json:"outboxItems"`
	DeadLetterItems    int            `json:"deadLetterItems"`
	ReconnectCount     int64          `json:"reconnectCount,string"`
	WebsocketRttMs     *int64         `json:"websocketRttMs,string"`
	UnavailableMetrics []string       `json:"unavailableMetrics"`
	HandlerMetrics     map[string]any `json:"handlerMetrics"`
}
