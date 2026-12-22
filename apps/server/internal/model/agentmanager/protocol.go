package agentmanager

import (
	"encoding/json"
	"time"
)

const (
	ProtocolVersion = "1"
	AgentTypeTask   = "task"
)

type Channel string

const (
	ChannelControl    Channel = "control"
	ChannelTask       Channel = "task"
	ChannelReport     Channel = "report"
	ChannelLog        Channel = "log"
	ChannelConfig     Channel = "config"
	ChannelDiagnostic Channel = "diagnostic"
)

const (
	MessageRegister         = "report.register"
	MessageHeartbeat        = "report.heartbeat"
	MessageStart            = "report.start"
	MessageRenew            = "report.renew"
	MessageComplete         = "report.complete"
	MessagePoll             = "task.poll"
	MessageLogs             = "log.append"
	MessageCommandAck       = "control.command.ack"
	MessageCommand          = "control.command"
	MessageConfigGet        = "config.get"
	MessageDiagnosticReport = "diagnostic.report"
	// MessageProfileChunk、MessageProfileFinish 是 Agent 回传按需采集的剖析文件的一片和采集结果。
	MessageProfileChunk  = "diagnostic.profile.chunk"
	MessageProfileFinish = "diagnostic.profile.finish"
)

type Envelope struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   *WireError      `json:"error,omitempty"`
}

type WireError struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// WireCodeTenantMaintenance 是租户维护中（含备份、恢复期间）Agent 上报被拒时的报错码，Retryable 为 true：Agent 保留要上报的内容、
// 不因此取消在跑的任务，稍后重报，维护结束后写入（2026-12-21 维护人定）。Agent 端 client/protocol 的 CodeTenantMaintenance 与它相同。
const WireCodeTenantMaintenance = 50003

type Identity struct {
	TenantId               string
	RuntimeEnvironmentId   int64
	EnvironmentCode        string
	MachineId              string
	AgentType              string
	AgentId                string
	BearerToken            string `json:"-"`
	AgentRecordId          int64
	Status                 string
	CertificateSubject     string
	CertificateFingerprint string
}

type Outbound struct {
	Channel Channel
	Type    string
	Payload any
	Key     string
}

// GatewayReport 是一个 Server 节点上报的 Agent 网关状态。没在运行时 Reason 是原因代码，与网关证书面板用同一套；
// Agents 是连在这个节点上的 Agent 数。
type GatewayReport struct {
	Running bool   `json:"running"`
	Reason  string `json:"reason"`
	Address string `json:"address"`
	Agents  int    `json:"agents"`
}

type ConnectionSnapshot struct {
	TenantId               string            `json:"tenantId"`
	NodeId                 int64             `json:"nodeId"`
	AgentType              string            `json:"agentType"`
	MachineId              string            `json:"machineId"`
	AgentId                string            `json:"agentId"`
	RuntimeEnvironmentId   int64             `json:"runtimeEnvironmentId"`
	EnvironmentCode        string            `json:"environmentCode"`
	CertificateSubject     string            `json:"certificateSubject,omitempty"`
	CertificateFingerprint string            `json:"certificateFingerprint,omitempty"`
	ProtocolVersion        string            `json:"protocolVersion"`
	ServerNode             string            `json:"serverNode"`
	Channels               []ChannelSnapshot `json:"channels"`
}

type ChannelSnapshot struct {
	Channel       Channel   `json:"channel"`
	Connected     bool      `json:"connected"`
	ConnectionId  string    `json:"connectionId"`
	ConnectedAt   time.Time `json:"connectedAt"`
	LastSeenAt    time.Time `json:"lastSeenAt"`
	RemoteAddress string    `json:"remoteAddress"`
}
