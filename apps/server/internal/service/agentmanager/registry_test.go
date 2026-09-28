package agentmanager

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	agentmodel "vogo/internal/model/agentmanager"
)

type blockedReportProvider struct {
	reportStarted chan struct{}
	releaseReport chan struct{}
}

func (p *blockedReportProvider) AgentType() string { return agentmodel.AgentTypeTask }
func (p *blockedReportProvider) Authenticate(context.Context, string, string) (agentmodel.Identity, error) {
	return agentmodel.Identity{}, nil
}
func (p *blockedReportProvider) Reauthenticate(context.Context, agentmodel.Identity) error {
	return nil
}
func (p *blockedReportProvider) Control(context.Context, agentmodel.Identity) ([]agentmodel.Outbound, error) {
	return []agentmodel.Outbound{{
		Channel: agentmodel.ChannelControl, Type: agentmodel.MessageCommand, Key: "cancel:1:2",
		Payload: agentmodel.TaskCommand{Id: "cancel:1:2", Type: "cancel", AttemptId: "1"},
	}}, nil
}
func (p *blockedReportProvider) Handle(context.Context, agentmodel.Identity, Message) (any, []agentmodel.Outbound, error) {
	select {
	case <-p.reportStarted:
	default:
		close(p.reportStarted)
	}
	<-p.releaseReport
	return nil, nil, nil
}

func TestConnectionSnapshotsRequireAllDataScope(t *testing.T) {
	raw, err := os.ReadFile("service.go")
	if err != nil {
		t.Fatal(err)
	}
	section := string(raw)
	for _, expected := range []string{
		"func (s *Service) ConnectionSnapshots(ctx context.Context, tenantID string)",
		"systemservice.Role().CurrentDataScope(ctx)",
		"scope.Scope != systemservice.DataScopeAll",
	} {
		if !strings.Contains(section, expected) {
			t.Fatalf("Agent connection administration must enforce all-data scope: missing %q", expected)
		}
	}
}

func TestRegistryReplacementDoesNotLetOldConnectionRemoveNewOne(t *testing.T) {
	registry := NewRegistry("server-a")
	identity := agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: "agent-a"}
	oldConnection := newConnection(nil, identity, agentmodel.ChannelControl, "old", "10.0.0.1:1", 8)
	newConnection := newConnection(nil, identity, agentmodel.ChannelControl, "new", "10.0.0.1:2", 8)

	if replaced := registry.Put(oldConnection); replaced != nil {
		t.Fatal("first connection unexpectedly replaced an existing connection")
	}
	if replaced := registry.Put(newConnection); replaced != oldConnection {
		t.Fatal("new connection must replace the old connection for the same agent/channel")
	}
	registry.Remove(identity, agentmodel.ChannelControl, oldConnection.id)

	snapshots := registry.List("tenant-a")
	if len(snapshots) != 1 || len(snapshots[0].Channels) != 1 {
		t.Fatalf("new connection was removed by stale cleanup: %#v", snapshots)
	}
	if snapshots[0].Channels[0].ConnectionId != "new" || snapshots[0].Channels[0].RemoteAddress != "10.0.0.1:2" {
		t.Fatalf("registry exposes the wrong live connection: %#v", snapshots[0].Channels[0])
	}
}

func TestRegistrySnapshotsAreTenantScopedAndDoNotExposeSecrets(t *testing.T) {
	registry := NewRegistry("server-a")
	first := newConnection(nil, agentmodel.Identity{
		TenantId: "tenant-a", AgentType: "task", AgentId: "agent-a", CertificateFingerprint: "fingerprint-a",
	}, agentmodel.ChannelReport, "connection-a", "10.0.0.1:1", 8)
	second := newConnection(nil, agentmodel.Identity{
		TenantId: "tenant-b", AgentType: "task", AgentId: "agent-b", CertificateFingerprint: "fingerprint-b",
	}, agentmodel.ChannelLog, "connection-b", "10.0.0.2:1", 8)
	registry.Put(first)
	registry.Put(second)
	first.touch(time.Now().UTC())

	snapshots := registry.List("tenant-a")
	if len(snapshots) != 1 || snapshots[0].TenantId != "tenant-a" || snapshots[0].AgentId != "agent-a" {
		t.Fatalf("tenant-scoped list leaked another tenant: %#v", snapshots)
	}
	if snapshots[0].CertificateFingerprint == "" || snapshots[0].ProtocolVersion != agentmodel.ProtocolVersion {
		t.Fatalf("safe connection metadata is incomplete: %#v", snapshots[0])
	}
}

func TestControlPumpDeliversWhileReportHandlingIsBlocked(t *testing.T) {
	provider := &blockedReportProvider{reportStarted: make(chan struct{}), releaseReport: make(chan struct{})}
	identity := agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: "agent-a"}
	go func() {
		_, _, _ = provider.Handle(context.Background(), identity, Message{Channel: agentmodel.ChannelReport, Type: agentmodel.MessageHeartbeat})
	}()
	select {
	case <-provider.reportStarted:
	case <-time.After(time.Second):
		t.Fatal("report handler did not block")
	}

	current := newConnection(nil, identity, agentmodel.ChannelControl, "control-a", "127.0.0.1:1", 4)
	service := New()
	service.certificateStateVerifier = func(context.Context, agentmodel.Identity) error { return nil }
	go service.controlLoop(current, provider, Config{PingInterval: 10 * time.Millisecond, WriteTimeout: 100 * time.Millisecond})
	select {
	case envelope := <-current.send:
		if envelope.Type != agentmodel.MessageCommand {
			t.Fatalf("unexpected control envelope while report is blocked: %#v", envelope)
		}
	case <-time.After(time.Second):
		t.Fatal("control command was blocked by report handling")
	}
	current.close()
	close(provider.releaseReport)
}

func TestControlPumpRetriesAfterWriteQueueBackpressure(t *testing.T) {
	provider := &blockedReportProvider{reportStarted: make(chan struct{}), releaseReport: make(chan struct{})}
	identity := agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: "agent-a"}
	current := newConnection(nil, identity, agentmodel.ChannelControl, "control-a", "127.0.0.1:1", 1)
	current.send <- agentmodel.Envelope{ID: "occupied", Type: "occupied"}
	service := New()
	service.certificateStateVerifier = func(context.Context, agentmodel.Identity) error { return nil }
	go service.controlLoop(current, provider, Config{PingInterval: 10 * time.Millisecond, WriteTimeout: 100 * time.Millisecond})

	// Let at least one control tick observe the full queue. If that condition
	// stopped the pump, draining this placeholder would never expose a command.
	time.Sleep(30 * time.Millisecond)
	<-current.send
	select {
	case envelope := <-current.send:
		if envelope.Type != agentmodel.MessageCommand {
			t.Fatalf("unexpected envelope after backpressure: %#v", envelope)
		}
	case <-time.After(time.Second):
		t.Fatal("control pump stopped permanently after write queue backpressure")
	}
	current.close()
}
