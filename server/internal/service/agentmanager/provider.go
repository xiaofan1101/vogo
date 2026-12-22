package agentmanager

import (
	"context"
	"encoding/json"

	agentmodel "vogo/internal/model/agentmanager"
)

type Message struct {
	Channel    agentmodel.Channel
	Type       string
	Payload    json.RawMessage
	RemoteHost string
}

type Provider interface {
	AgentType() string
	Authenticate(ctx context.Context, bearer, claimedAgentID string) (agentmodel.Identity, error)
	Reauthenticate(ctx context.Context, identity agentmodel.Identity) error
	// OpenControl 为一条 control 连接打开命令来源，连接结束时 Close。
	OpenControl(identity agentmodel.Identity) ControlSource
	// Handle 处理一条消息并返回应答。要推给 Agent 的东西一律先写库或 Redis，由持有对应通道的 Server 节点去取（见 ControlSource）：
	// 同一个 Agent 的各条通道可能连在不同的 Server 节点上，不能在这里直接推给另一条通道。
	Handle(ctx context.Context, identity agentmodel.Identity, message Message) (payload any, err error)
}

// ControlSource 是一条 control 连接的命令来源。
type ControlSource interface {
	// Pending 返回现在还要 Agent 处理的命令，每个控制周期调用一次；不核对凭证，下发前由网关复核。
	Pending(ctx context.Context) ([]agentmodel.Outbound, error)
	Close()
}
