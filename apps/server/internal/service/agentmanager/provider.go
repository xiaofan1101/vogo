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
	Control(ctx context.Context, identity agentmodel.Identity) ([]agentmodel.Outbound, error)
	// Handle 处理一条消息并返回应答。要推给 Agent 的东西一律先写库或 Redis，由持有对应通道的 Server 节点去取（见 Control）：
	// 同一个 Agent 的各条通道可能连在不同的 Server 节点上，不能在这里直接推给另一条通道。
	Handle(ctx context.Context, identity agentmodel.Identity, message Message) (payload any, err error)
}
