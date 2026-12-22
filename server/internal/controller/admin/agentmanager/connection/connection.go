package connection

import (
	"time"

	connectionv1 "vogo/api/admin/agentmanager/connection/v1"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	agentmodel "vogo/internal/model/agentmanager"
)

func toAPIConnection(snapshot agentmodel.ConnectionSnapshot) connectionv1.Item {
	channels := make([]connectionv1.ChannelItem, 0, len(snapshot.Channels))
	for _, channel := range snapshot.Channels {
		channels = append(channels, connectionv1.ChannelItem{
			Channel: string(channel.Channel), Connected: channel.Connected,
			ConnectedAt: formatTime(channel.ConnectedAt), LastSeenAt: formatTime(channel.LastSeenAt),
			RemoteAddress: channel.RemoteAddress,
		})
	}
	return connectionv1.Item{
		NodeId:  snapshot.NodeId,
		AgentId: snapshot.AgentId, MachineId: snapshot.MachineId, AgentType: snapshot.AgentType,
		EnvironmentId: snapshot.RuntimeEnvironmentId, EnvironmentCode: snapshot.EnvironmentCode,
		ProtocolVersion: snapshot.ProtocolVersion, ServerNode: snapshot.ServerNode,
		CertificateFingerprint: snapshot.CertificateFingerprint, Channels: channels,
	}
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func missingTenantContextError() error {
	return inputerror.New(consts.CodeInvalidToken, "agent.tenant_context_missing")
}
