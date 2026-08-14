package agentmanager

type PageInput struct {
	Page     int
	PageSize int
}

type RuntimeEnvironmentListInput struct {
	PageInput
	Keyword string
	Status  string
}

type PlatformRuntimeEnvironmentListInput struct {
	RuntimeEnvironmentListInput
	TenantId string
}

type RuntimeEnvironmentItem struct {
	Id          int64
	TenantId    string
	Code        string
	Name        string
	Description string
	IsDefault   bool
	Status      string
	NodeCount   int
	OnlineCount int
	UpdatedAt   string
}

type RuntimeEnvironmentListOutput struct {
	Items []RuntimeEnvironmentItem
	Total int
}

type RuntimeEnvironmentOption struct {
	Id               int64
	Code             string
	Name             string
	IsDefault        bool
	TrustedExecution bool
}

type RuntimeEnvironmentSaveInput struct {
	Id          int64
	Code        string
	Name        string
	Description string
	Enabled     bool
}

type PlatformRuntimeEnvironmentSaveInput struct {
	RuntimeEnvironmentSaveInput
	TenantId string
}

type RuntimeEnvironmentStatusInput struct {
	Id      int64
	Enabled bool
}

type PlatformRuntimeEnvironmentStatusInput struct {
	RuntimeEnvironmentStatusInput
	TenantId string
}

type PlatformTenantOption struct {
	Id     string
	Name   string
	Status int
}

type ConfigurationListInput struct {
	PageInput
	EnvironmentId int64
	AgentType     string
	Status        string
}

type ConfigurationItem struct {
	Id                   int64
	RuntimeEnvironmentId int64
	EnvironmentCode      string
	EnvironmentName      string
	AgentType            string
	RouteStrategy        string
	BlockStrategy        string
	MaxConcurrency       int
	TrustedExecution     bool
	Settings             map[string]any
	SecretSettings       []SecretSettingItem
	Revision             int64
	Status               string
	UpdatedAt            string
}

type SecretSettingItem struct {
	Key            string
	Provider       string
	Ciphertext     string
	KeyId          string
	Region         string
	Endpoint       string
	VaultUrl       string
	KeyVersion     string
	Algorithm      string
	AuthMethod     string
	Configured     bool
	AuthConfigured bool
	Value          string
	AuthConfig     map[string]string
}

type SecretSettingSaveInput struct {
	Key        string
	Provider   string
	Value      string
	Ciphertext string
	KeyId      string
	Region     string
	Endpoint   string
	VaultUrl   string
	KeyVersion string
	Algorithm  string
	AuthMethod string
	AuthConfig map[string]string
}

type ConfigurationListOutput struct {
	Items []ConfigurationItem
	Total int
}

type ConfigurationSaveInput struct {
	Id                   int64
	RuntimeEnvironmentId int64
	AgentType            string
	RouteStrategy        string
	BlockStrategy        string
	MaxConcurrency       int
	TrustedExecution     bool
	Settings             map[string]any
	SecretSettings       []SecretSettingSaveInput
	Enabled              bool
}

type NodeListInput struct {
	PageInput
	Keyword              string
	RuntimeEnvironmentId int64
	AgentType            string
	Status               string
}

type NodeItem struct {
	Id                     int64
	RuntimeEnvironmentId   int64
	EnvironmentCode        string
	EnvironmentName        string
	AgentType              string
	AgentId                string
	Name                   string
	Hostname               string
	Ip                     string
	Version                string
	Os                     string
	Arch                   string
	Labels                 map[string]string
	Capabilities           []string
	TotalSlots             int
	AvailableSlots         int
	ConfigRevision         int64
	Status                 string
	RegisteredAt           string
	LastSeenAt             string
	CredentialExpiresAt    string
	CertificateFingerprint string
	UpdatedAt              string
}

type NodeListOutput struct {
	Items []NodeItem
	Total int
}

type NodeCredentialInput struct {
	Id                   int64
	RuntimeEnvironmentId int64
	AgentType            string
	AgentId              string
	Name                 string
	ExpiresAt            string
}

type NodeCredentialOutput struct {
	Id        int64
	TokenId   string
	Token     string
	CreatedAt string
	ExpiresAt string
}

type NodeStatusInput struct {
	Id      int64
	Enabled bool
}

type NodeDrainInput struct {
	Id       int64
	Draining bool
}

type CertificateAuthorityListInput struct {
	PageInput
	EnvironmentId int64
	Status        string
}

type CertificateAuthorityItem struct {
	Id                   int64
	RuntimeEnvironmentId int64
	EnvironmentCode      string
	EnvironmentName      string
	Name                 string
	CertificatePem       string
	Fingerprint          string
	SerialNumber         string
	NotBefore            string
	NotAfter             string
	Status               string
	PrivateKeyConfigured bool
	UpdatedAt            string
}

type CertificateAuthorityListOutput struct {
	Items []CertificateAuthorityItem
	Total int
}

type CertificateAuthoritySaveInput struct {
	Id                   int64
	RuntimeEnvironmentId int64
	Name                 string
	CertificatePem       string
	PrivateKeyPem        string
	Enabled              bool
}

type CertificateAuthorityStatusInput struct {
	Id      int64
	Enabled bool
}

type NodeCertificateIssueInput struct {
	NodeId                 int64
	CertificateAuthorityId int64
	ValidityDays           int
}

type NodeCertificateIssueOutput struct {
	CertificateId  int64
	CertificatePem string
	PrivateKeyPem  string
	Fingerprint    string
	SerialNumber   string
	NotAfter       string
}

type NodeCertificateRevokeInput struct {
	CertificateId int64
}

type DiagnosticListInput struct {
	PageInput
	RuntimeEnvironmentId int64
	NodeId               int64
	AgentType            string
	CollectedFrom        string
	CollectedTo          string
}

type DiagnosticItem struct {
	Id                   int64
	RuntimeEnvironmentId int64
	EnvironmentName      string
	NodeId               int64
	AgentId              string
	AgentName            string
	AgentType            string
	CollectedAt          string
	CpuPercent           float64
	MemoryBytes          int64
	HeapBytes            int64
	DiskFreeBytes        int64
	Goroutines           int
	GcPauseNs            int64
	OpenFds              int
	RunningTasks         int
	QueueDepth           int
	SpoolBytes           int64
	OutboxItems          int
	DeadLetterItems      int
	ReconnectCount       int64
	WebsocketRttMs       int64
	HandlerMetrics       map[string]any
}

type DiagnosticListOutput struct {
	Items []DiagnosticItem
	Total int
}

type DiagnosticReport struct {
	CollectedAt     string         `json:"collectedAt"`
	CpuPercent      float64        `json:"cpuPercent"`
	MemoryBytes     int64          `json:"memoryBytes"`
	HeapBytes       int64          `json:"heapBytes"`
	DiskFreeBytes   int64          `json:"diskFreeBytes"`
	Goroutines      int            `json:"goroutines"`
	GcPauseNs       int64          `json:"gcPauseNs"`
	OpenFds         int            `json:"openFds"`
	RunningTasks    int            `json:"runningTasks"`
	QueueDepth      int            `json:"queueDepth"`
	SpoolBytes      int64          `json:"spoolBytes"`
	OutboxItems     int            `json:"outboxItems"`
	DeadLetterItems int            `json:"deadLetterItems"`
	ReconnectCount  int64          `json:"reconnectCount"`
	WebsocketRttMs  int64          `json:"websocketRttMs"`
	HandlerMetrics  map[string]any `json:"handlerMetrics"`
}

type ConfigGetRequest struct {
	KnownRevision int64 `json:"knownRevision"`
}

type ConfigGetResponse struct {
	Revision int64          `json:"revision"`
	Changed  bool           `json:"changed"`
	Settings map[string]any `json:"settings,omitempty"`
}
