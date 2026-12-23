package v1

// MasterKeyItem 是一把主密钥：本地模式是指纹；KMS 是服务商、区域、密钥编号（访问凭据走云厂商角色，不在这里）。
type MasterKeyItem struct {
	Mode        string `json:"mode"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	KeyId       string `json:"keyId"`
	KeyVersion  string `json:"keyVersion"`
	Endpoint    string `json:"endpoint"`
	Fingerprint string `json:"fingerprint"`
	// Ref 是这把主密钥在信封里的标识。
	Ref       string `json:"ref"`
	AddedAt   string `json:"addedAt"`
	RetiredAt string `json:"retiredAt"`
}

// RewrapItem 是最近一次重新加密任务的进度；Remaining 是扫描完时各主密钥（按 ref）还剩的信封数。
type RewrapItem struct {
	State      string           `json:"state"`
	StartedAt  string           `json:"startedAt"`
	FinishedAt string           `json:"finishedAt"`
	StartedBy  string           `json:"startedBy"`
	Fields     int              `json:"fields"`
	Done       int              `json:"done"`
	Rows       int64            `json:"rows"`
	Rewrapped  int64            `json:"rewrapped"`
	Failed     int64            `json:"failed"`
	LastError  string           `json:"lastError"`
	Remaining  map[string]int64 `json:"remaining"`
}

// LocalKeyHoldingItem 是一把本地主密钥在在线 Server 节点上的持有情况：role 同 ServerNodeMasterKeyItem；
// held 是持有它的在线节点数，missingNodes 是缺它的在线节点（节点名加节点号），缺的在「Server中心 → Server节点」同步。
type LocalKeyHoldingItem struct {
	Fingerprint  string   `json:"fingerprint"`
	GeneratedAt  string   `json:"generatedAt"`
	Role         string   `json:"role"`
	Held         int      `json:"held"`
	MissingNodes []string `json:"missingNodes"`
}

// LocalKeyItem 是处理本次请求的节点持有的一把本地主密钥。
type LocalKeyItem struct {
	Fingerprint string `json:"fingerprint"`
	// GeneratedAt 是生成时间（UTC RFC3339）：取文件名里的生成时间和文件修改时间中较早的一个。
	GeneratedAt string `json:"generatedAt"`
}

// NodeProbe 是在线节点最近一次主密钥探测。缺少报告时 probedAt 为空。
type NodeProbe struct {
	NodeId      int64  `json:"nodeId"`
	Name        string `json:"name"`
	ProbedAt    string `json:"probedAt"`
	ProbeStatus string `json:"probeStatus"`
	ProbeCheck  string `json:"probeCheck"`
	ProbeReason string `json:"probeReason"`
}
