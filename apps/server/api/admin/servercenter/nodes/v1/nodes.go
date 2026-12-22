package v1

// Item 是一个 Server 节点：在运行的 Server 进程，或已退出、节点号还没被别的进程复用的（online 为 false）。
type Item struct {
	NodeId     int64  `json:"nodeId"`
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	PodName    string `json:"podName"`
	InstanceId string `json:"instanceId"`
	Ip         string `json:"ip"`
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	// BuiltAt 是程序的构建时间（UTC RFC3339）；不是发布构建（go run、go build）时为空。
	BuiltAt string `json:"builtAt"`
	// StartedAt、LastRenewAt 是进程启动时间和最近一次续约时间（UTC RFC3339）。
	StartedAt   string `json:"startedAt"`
	LastRenewAt string `json:"lastRenewAt"`
	Online      bool   `json:"online"`
	// Current 表示这是处理本次请求的节点。
	Current bool `json:"current"`
	// MasterKeys 是这个节点最近一次上报时持有的本地主密钥指纹；MasterKeysReportedAt 为空表示还没上报过。
	MasterKeys           []string `json:"masterKeys"`
	MasterKeysReportedAt string   `json:"masterKeysReportedAt"`
	// Gateway 是这个节点最近上报的 Agent 网关状态；节点离线或还没上报时为空。
	Gateway *GatewayItem `json:"gateway"`
	// Probe 是这个节点最近一次主密钥探测；节点离线时为空。
	Probe *ProbeItem `json:"probe"`
}

// ProbeItem 是一个节点最近一次主密钥探测，取值同「Server中心 → 加密主密钥」的探测结果；还没上报时 probedAt 为空。
type ProbeItem struct {
	ProbedAt    string `json:"probedAt"`
	ProbeStatus string `json:"probeStatus"`
	ProbeCheck  string `json:"probeCheck"`
	ProbeReason string `json:"probeReason"`
}

// GatewayItem 是一个节点上 Agent 网关的状态：没在运行时 reason 是原因代码，agents 是连在这个节点上的 Agent 数。
type GatewayItem struct {
	Running bool   `json:"running"`
	Reason  string `json:"reason"`
	Address string `json:"address"`
	Agents  int    `json:"agents"`
}

// MasterKeyItem 是一把本地主密钥：role 是 current（当前）、history（历史）、unused（后台生成、还没启用）、
// unregistered（节点上有、但不是后台生成的，不能同步）。
type MasterKeyItem struct {
	Fingerprint string `json:"fingerprint"`
	GeneratedAt string `json:"generatedAt"`
	Role        string `json:"role"`
}

// SyncResultItem 是一台目标节点上一把主密钥的同步结果：status 是 synced、already、failed、unconfirmed，message 是对应提示。
type SyncResultItem struct {
	NodeId      int64  `json:"nodeId"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Status      string `json:"status"`
	Message     string `json:"message"`
}
