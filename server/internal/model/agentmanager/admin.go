package agentmanager

import (
	"vogo-agent-hostdisk"

	"vogo/internal/model"
)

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
	model.AuditInfo
	Id          int64
	TenantId    string
	Code        string
	Name        string
	Description string
	IsDefault   bool
	Status      string
	NodeCount   int
	OnlineCount int
}

type RuntimeEnvironmentListOutput struct {
	Items []RuntimeEnvironmentItem
	Total int
}

type RuntimeEnvironmentOption struct {
	Id        int64
	Code      string
	Name      string
	IsDefault bool
}

type RuntimeEnvironmentCreateInput struct {
	Code        string
	Name        string
	Description string
	Enabled     bool
}

type RuntimeEnvironmentUpdateInput struct {
	Id int64
	RuntimeEnvironmentCreateInput
}

type PlatformRuntimeEnvironmentCreateInput struct {
	RuntimeEnvironmentCreateInput
	TenantId string
}

type PlatformRuntimeEnvironmentUpdateInput struct {
	RuntimeEnvironmentUpdateInput
	TenantId string
}

type RuntimeEnvironmentStatusInput struct {
	Ids     []int64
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
	model.AuditInfo
	Id                      int64
	RuntimeEnvironmentId    int64
	EnvironmentCode         string
	EnvironmentName         string
	AgentType               string
	CertificateAuthorityId  int64
	CertificateValidityDays int
	Revision                int64
	Status                  string
}

type ConfigurationListOutput struct {
	Items []ConfigurationItem
	Total int
}

type ConfigurationCreateInput struct {
	RuntimeEnvironmentId    int64
	AgentType               string
	CertificateAuthorityId  int64
	CertificateValidityDays int
	Enabled                 bool
}

type ConfigurationUpdateInput struct {
	Id int64
	ConfigurationCreateInput
}

type EnrollmentTicketOutput struct {
	Token     string
	ExpiresAt string
}

type ConfigurationPackageInput struct {
	ConfigurationId int64
	OS              string
	Arch            string
	Activation      string
	ValidityMinutes int
}

type ConfigurationPackageOutput struct {
	Content  []byte
	Filename string
	Version  string
	SHA256   string
}

type PackageTarget struct {
	OS             string
	Arch           string
	Available      bool
	Reason         string
	FileName       string
	Version        string
	TemplateSHA256 string
}

type ConfigurationPackageReadinessOutput struct {
	Ready   bool
	Reasons []string
	Version string
	Targets []PackageTarget
}

type GatewayCertificateStatus struct {
	Configured            bool
	Ready                 bool
	Running               bool
	Address               string
	Source                string
	Reason                string
	Fingerprint           string
	RootFingerprint       string
	ChainCertificateCount int
	ChainVerified         bool
	TrustStatus           string
	TrustRequirement      string
	Subject               string
	NotBefore             string
	NotAfter              string
	UpdatedAt             string
}

type NodeListInput struct {
	PageInput
	Keyword              string
	RuntimeEnvironmentId int64
	AgentType            string
	Status               string
}

type NodeItem struct {
	model.AuditInfo
	Id                   int64
	RuntimeEnvironmentId int64
	EnvironmentCode      string
	EnvironmentName      string
	AgentType            string
	MachineId            string
	AgentId              string
	Name                 string
	Hostname             string
	Ip                   string
	Version              string
	Os                   string
	Arch                 string
	Labels               map[string]string
	Capabilities         []string
	TotalSlots           int
	AvailableSlots       int
	// ConfigRevision 是 Agent 最近一次确认的配置版本，CurrentConfigRevision 是所属环境当前启用的配置版本（没有时为 0）。
	ConfigRevision         int64
	CurrentConfigRevision  int64
	Status                 string
	DrainRequested         bool
	RegisteredAt           string
	LastSeenAt             string
	CredentialExpiresAt    string
	CertificateFingerprint string
}

type NodeListOutput struct {
	Items []NodeItem
	Total int
}

type NodeStatusInput struct {
	Ids     []int64
	Enabled bool
}

type NodeApproveInput struct {
	Id int64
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
	model.AuditInfo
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
}

type CertificateAuthorityListOutput struct {
	Items []CertificateAuthorityItem
	Total int
}

type CertificateAuthorityCreateInput struct {
	RuntimeEnvironmentId int64
	Name                 string
	CertificatePem       string
	PrivateKeyPem        string
	Enabled              bool
}

type CertificateAuthorityUpdateInput struct {
	Id int64
	CertificateAuthorityCreateInput
}

type CertificateAuthorityStatusInput struct {
	Ids     []int64
	Enabled bool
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
	CpuPercent           *float64
	MemoryBytes          *int64
	HeapBytes            int64
	DiskFreeBytes        *int64
	Goroutines           int
	GcPauseNs            int64
	OpenFds              *int
	RunningTasks         int
	QueueDepth           int
	SpoolBytes           int64
	OutboxItems          int
	DeadLetterItems      int
	ReconnectCount       int64
	WebsocketRttMs       *int64
	UnavailableMetrics   []string
	HandlerMetrics       map[string]any
	// 所在机器的数字；上面的 CPU、内存是 Agent 进程自己的。
	HostCpuPercent  *float64
	HostMemoryTotal *int64
	HostMemoryUsed  *int64
}

type DiagnosticListOutput struct {
	Items       []DiagnosticItem
	Total       int
	TotalCapped bool
}

// DiagnosticAnalysisInput 是一个节点的诊断汇总条件；时间是 RFC3339，可以不填。
type DiagnosticAnalysisInput struct {
	NodeId        int64
	CollectedFrom string
	CollectedTo   string
}

// DiagnosticTrendPoint 是趋势线上的一个点：从 At 起的一段时间里各指标的最大值，采不到的指标为空。
type DiagnosticTrendPoint struct {
	At             string
	CpuPercent     *float64
	MemoryBytes    *int64
	QueueDepth     int
	WebsocketRttMs *int64
	// 所在机器的 CPU 和内存使用率。
	HostCpuPercent    *float64
	HostMemoryPercent *float64
}

// DiagnosticAnalysisOutput 是一个节点的诊断汇总；范围内没有采样时 Recent 和 Points 都为空。
type DiagnosticAnalysisOutput struct {
	From                string
	To                  string
	BucketSeconds       int
	SampleCount         int
	FirstReconnectCount int64
	Recent              []DiagnosticItem
	Points              []DiagnosticTrendPoint
}

type DiagnosticReport struct {
	CollectedAt        string         `json:"collectedAt"`
	CpuPercent         *float64       `json:"cpuPercent,omitempty"`
	MemoryBytes        *int64         `json:"memoryBytes,omitempty"`
	HeapBytes          int64          `json:"heapBytes"`
	DiskFreeBytes      *int64         `json:"diskFreeBytes,omitempty"`
	Goroutines         int            `json:"goroutines"`
	GcPauseNs          int64          `json:"gcPauseNs"`
	OpenFds            *int           `json:"openFds,omitempty"`
	RunningTasks       int            `json:"runningTasks"`
	QueueDepth         int            `json:"queueDepth"`
	SpoolBytes         int64          `json:"spoolBytes"`
	OutboxItems        int            `json:"outboxItems"`
	DeadLetterItems    int            `json:"deadLetterItems"`
	ReconnectCount     int64          `json:"reconnectCount"`
	WebsocketRttMs     *int64         `json:"websocketRttMs,omitempty"`
	UnavailableMetrics []string       `json:"unavailableMetrics,omitempty"`
	HandlerMetrics     map[string]any `json:"handlerMetrics"`
	// 所在机器的数字；上面的 CPU、内存是 Agent 进程自己的。
	HostCpuPercent  *float64        `json:"hostCpuPercent,omitempty"`
	HostMemoryTotal *int64          `json:"hostMemoryTotal,omitempty"`
	HostMemoryUsed  *int64          `json:"hostMemoryUsed,omitempty"`
	HostDisks       []hostdisk.Disk `json:"hostDisks,omitempty"`
}

// NodeTrendPoint 是一个时间段的峰值；这一段没有采到的指标为空。Host 开头的是所在机器的，其余是 Agent 进程自己的。
type NodeTrendPoint struct {
	At                string
	HostCpuPercent    *float64
	HostMemoryPercent *float64
	HostDiskPercent   *float64
	CpuPercent        *float64
	MemoryBytes       *int64
	Goroutines        *int
}

// NodeResources 是一个 Agent 节点最近一次上报的资源情况和一段时间的趋势；从来没有上报过时 Latest 为空。
type NodeResources struct {
	Range  string
	Points []NodeTrendPoint
	Latest *DiagnosticItem
	// Stale 为 true 表示节点不在线，或者最近一次上报已经过去太久，数字不代表现在。
	Stale   bool
	Disks   []hostdisk.Disk
	DisksAt string
}

type ConfigGetRequest struct {
	KnownRevision int64 `json:"knownRevision"`
}

type ConfigGetResponse struct {
	Revision int64          `json:"revision"`
	Changed  bool           `json:"changed"`
	Settings map[string]any `json:"settings,omitempty"`
}
