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
	Handle(ctx context.Context, identity agentmodel.Identity, message Message) (payload any, outbound []agentmodel.Outbound, err error)
}
