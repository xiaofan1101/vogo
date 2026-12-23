package protocol

import "vogo-agent-hostdisk"

// 这里是 control、config、diagnostic 三条通道的消息，各种 Agent 都一样。report、task、log 三条通道
// 传的是具体 Agent 的业务消息，放在各自的模块里。

const (
	MessageCommand          = "control.command"
	MessageCommandAck       = "control.command.ack"
	MessageConfigGet        = "config.get"
	MessageDiagnosticReport = "diagnostic.report"
	MessageProfileChunk     = "diagnostic.profile.chunk"
	MessageProfileFinish    = "diagnostic.profile.finish"
)

// MaxControlCommands 是本地排队的控制命令上限：1000 个在跑的执行各来一条取消，再加一条排空或恢复。
const MaxControlCommands = 1001

const (
	CommandCancel = "cancel"
	CommandDrain  = "drain"
	CommandResume = "resume"
	// CommandProfile 要求 Agent 采集一份 pprof 剖析，采完经诊断通道分片传回。
	CommandProfile = "profile"

	CommandStatusAccepted  = "accepted"
	CommandStatusCompleted = "completed"
	CommandStatusFailed    = "failed"
)

type Command struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	AttemptID string `json:"attemptId,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// ProfileTypes、Seconds 只用于采集剖析命令：要采的几种剖析和按时长采集的剖析共用的时长（只有快照类时为 0）。
	ProfileTypes    []string `json:"profileTypes,omitempty"`
	Seconds         int      `json:"seconds,omitempty"`
	ValidationError string   `json:"-"`
}

type CommandAckRequest struct {
	AgentID   string `json:"agentId"`
	CommandID string `json:"commandId"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}

type ConfigGetRequest struct {
	KnownRevision int64 `json:"knownRevision"`
}

type ConfigGetResponse struct {
	Revision int64          `json:"revision"`
	Changed  bool           `json:"changed"`
	Settings map[string]any `json:"settings,omitempty"`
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
	// 下面是所在机器的数字，上面的 CPU、内存是 Agent 进程自己的。
	HostCpuPercent  *float64        `json:"hostCpuPercent,omitempty"`
	HostMemoryTotal *int64          `json:"hostMemoryTotal,omitempty"`
	HostMemoryUsed  *int64          `json:"hostMemoryUsed,omitempty"`
	HostDisks       []hostdisk.Disk `json:"hostDisks,omitempty"`
}

// DiagnosticProfileChunk 是回传打包的剖析文件（zip）的一片，Data 是 base64；ID 是采集命令的编号。
type DiagnosticProfileChunk struct {
	ID   string `json:"id"`
	Seq  int    `json:"seq"`
	Data string `json:"data"`
}

// DiagnosticProfileResult 是一次采集的结果：成功时带文件大小和 SHA-256，失败时带原因。
type DiagnosticProfileResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

// TransportStats 是填进诊断报告的连接状态，不直接上线路。
type TransportStats struct {
	ReconnectCount int64
	WebsocketRTTMs *int64
	QueueDepth     int
}
