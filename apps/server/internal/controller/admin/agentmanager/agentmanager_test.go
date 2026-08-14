package agentmanager

import (
	"testing"
	"time"

	agentmodel "vogo/internal/model/agentmanager"
)

func TestConnectionMappingOmitsInternalConnectionIDAndKeepsChannelMetadata(t *testing.T) {
	now := time.Date(2026, 8, 13, 1, 2, 3, 0, time.UTC)
	item := toAPIConnection(agentmodel.ConnectionSnapshot{
		TenantId: "tenant-a", MachineId: "machine-a", AgentId: "agent-a", AgentType: "task",
		RuntimeEnvironmentId: 9, EnvironmentCode: "production",
		ProtocolVersion: "1", ServerNode: "server-a", CertificateFingerprint: "ABC",
		Channels: []agentmodel.ChannelSnapshot{{
			Channel: agentmodel.ChannelControl, Connected: true, ConnectedAt: now,
			LastSeenAt: now, RemoteAddress: "127.0.0.1:1234", ConnectionId: "internal-id",
		}},
	})
	if item.MachineId != "machine-a" || item.AgentId != "agent-a" || item.EnvironmentId != 9 || item.EnvironmentCode != "production" || item.ServerNode != "server-a" || item.CertificateFingerprint != "ABC" {
		t.Fatalf("connection metadata was not mapped: %#v", item)
	}
	if len(item.Channels) != 1 || item.Channels[0].Channel != "control" || item.Channels[0].ConnectedAt == "" {
		t.Fatalf("channel metadata was not mapped: %#v", item.Channels)
	}
}
