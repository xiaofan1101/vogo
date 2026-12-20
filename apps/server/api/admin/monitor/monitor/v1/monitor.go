package v1

// OsInfo 操作系统信息
type OsInfo struct {
	Hostname string `json:"hostname"`
	Os       string `json:"os"`
	Arch     string `json:"arch"`
}

// RuntimeInfo 运行时信息
type RuntimeInfo struct {
	Version      string `json:"version" dc:"Server 发布版本，构建时注入，未注入为 dev"`
	Commit       string `json:"commit" dc:"构建所用的 Git 提交哈希，未注入为 dev；镜像构建未传 VOGO_COMMIT 时为 unknown"`
	BuildTime    string `json:"buildTime" dc:"构建时间（UTC，RFC 3339），未注入为 dev"`
	GoVersion    string `json:"goVersion"`
	GoroutineNum int    `json:"goroutineNum"`
	CpuNum       int    `json:"cpuNum"`
	Uptime       int64  `json:"uptime"`
}

// MemoryInfo 内存信息
type MemoryInfo struct {
	Alloc      uint64 `json:"alloc"`
	TotalAlloc uint64 `json:"totalAlloc"`
	Sys        uint64 `json:"sys"`
	NumGC      uint32 `json:"numGC"`
}

type CpuInfo struct {
	Available     bool    `json:"available"`
	UsagePercent  float64 `json:"usagePercent"`
	UserSeconds   float64 `json:"userSeconds"`
	SystemSeconds float64 `json:"systemSeconds"`
}

type DiskInfo struct {
	Available bool   `json:"available"`
	Total     uint64 `json:"total"`
	Used      uint64 `json:"used"`
	Free      uint64 `json:"free"`
	Message   string `json:"message"`
}

type NetworkInfo struct {
	Available     bool   `json:"available"`
	ReceivedBytes uint64 `json:"receivedBytes"`
	SentBytes     uint64 `json:"sentBytes"`
	Message       string `json:"message"`
}

type HostInfo struct {
	Available            bool    `json:"available"`
	CpuPercent           float64 `json:"cpuPercent"`
	MemoryTotal          uint64  `json:"memoryTotal"`
	MemoryUsed           uint64  `json:"memoryUsed"`
	MemoryPercent        float64 `json:"memoryPercent"`
	DiskTotal            uint64  `json:"diskTotal"`
	DiskUsed             uint64  `json:"diskUsed"`
	DiskFree             uint64  `json:"diskFree"`
	DiskPercent          float64 `json:"diskPercent"`
	NetworkReceivedBytes uint64  `json:"networkReceivedBytes"`
	NetworkSentBytes     uint64  `json:"networkSentBytes"`
	Uptime               uint64  `json:"uptime"`
	Message              string  `json:"message"`
}

type ProcessInfo struct {
	Available   bool    `json:"available"`
	CpuPercent  float64 `json:"cpuPercent"`
	MemoryBytes uint64  `json:"memoryBytes"`
	HeapAlloc   uint64  `json:"heapAlloc"`
	HeapSys     uint64  `json:"heapSys"`
	Goroutines  int     `json:"goroutines"`
	NumGC       uint32  `json:"numGC"`
	Uptime      int64   `json:"uptime"`
	Message     string  `json:"message"`
}

type DatabaseInfo struct {
	Available       bool   `json:"available"`
	OpenConnections int    `json:"openConnections"`
	InUse           int    `json:"inUse"`
	Idle            int    `json:"idle"`
	WaitCount       int64  `json:"waitCount"`
	WaitDurationMs  int64  `json:"waitDurationMs"`
	MaxOpen         int    `json:"maxOpen"`
	Message         string `json:"message"`
}

type RedisInfo struct {
	Available bool   `json:"available"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

type SlowRequestInfo struct {
	Available   bool              `json:"available"`
	ThresholdMs int               `json:"thresholdMs"`
	Count       int               `json:"count"`
	Items       []SlowRequestItem `json:"items"`
	Message     string            `json:"message"`
}

type SlowRequestItem struct {
	Method    string `json:"method"`
	Url       string `json:"url"`
	Status    int    `json:"status"`
	Duration  int    `json:"duration"`
	Username  string `json:"username"`
	CreatedAt string `json:"createdAt"`
}

type MonitorOverviewSummary struct {
	RequestCount        int64   `json:"requestCount"`
	ErrorRate           float64 `json:"errorRate"`
	P95Ms               float64 `json:"p95Ms"`
	SlowCount           int64   `json:"slowCount"`
	ActiveMemberCount   int64   `json:"activeMemberCount"`
	OnlineAdminCount    int     `json:"onlineAdminCount"`
	PendingTaskCount    int64   `json:"pendingTaskCount"`
	UnavailableServices int     `json:"unavailableServices"`
	FiringAlertCount    int64   `json:"firingAlertCount"`
	TelemetryDropped    uint64  `json:"telemetryDropped"`
}

type MonitorHostTrendItem struct {
	At                string  `json:"at"`
	InstanceId        string  `json:"instanceId"`
	Available         bool    `json:"available"`
	CpuPercent        float64 `json:"cpuPercent"`
	MemoryPercent     float64 `json:"memoryPercent"`
	DiskPercent       float64 `json:"diskPercent"`
	ProcessCpuPercent float64 `json:"processCpuPercent"`
	ProcessMemory     int64   `json:"processMemory"`
	DatabaseAvailable bool    `json:"databaseAvailable"`
	RedisAvailable    bool    `json:"redisAvailable"`
	Message           string  `json:"message"`
}
