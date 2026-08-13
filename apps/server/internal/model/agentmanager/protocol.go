package agentmanager

import (
	"encoding/json"
	"time"
)

const (
	ProtocolVersion = "3"
	AgentTypeTask   = "task"
)

type Channel string

const (
	ChannelControl Channel = "control"
	ChannelTask    Channel = "task"
	ChannelReport  Channel = "report"
	ChannelLog     Channel = "log"
)

const (
	MessageRegister   = "report.register"
	MessageHeartbeat  = "report.heartbeat"
	MessageStart      = "report.start"
	MessageRenew      = "report.renew"
	MessageComplete   = "report.complete"
	MessagePoll       = "task.poll"
	MessageLogs       = "log.append"
	MessageCommandAck = "control.command.ack"
	MessageCommand    = "control.command"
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

type Identity struct {
	TenantId               string
	AgentType              string
	AgentId                string
	BearerToken            string `json:"-"`
	AgentRecordId          int64
	ExecutorGroup          string
	ExecutorGroupId        int64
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

type ConnectionSnapshot struct {
	TenantId               string            `json:"tenantId"`
	AgentType              string            `json:"agentType"`
	AgentId                string            `json:"agentId"`
	ExecutorGroup          string            `json:"executorGroup,omitempty"`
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
