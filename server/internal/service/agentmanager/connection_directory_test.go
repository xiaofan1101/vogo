package agentmanager

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/servernode"
	agentmodel "vogo/internal/model/agentmanager"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func directoryTestEntry(agentID string, channel agentmodel.Channel, connectionID, serverNode string, connectedAt time.Time) directoryEntry {
	return directoryEntry{
		TenantId: "tenant-a", RuntimeEnvironmentId: 7, EnvironmentCode: "env-a", AgentType: "task", MachineId: "machine-" + agentID,
		AgentId: agentID, Channel: channel, ConnectionId: connectionID, ConnectedAt: connectedAt, LastSeenAt: connectedAt,
		RemoteAddress: "10.0.0.1:1", ServerNode: serverNode,
	}
}

// 管理页按「Agent + Server 节点」合并：通道分在两个节点上时是两行，新连上的那行在前；只列所选租户的。
func TestSnapshotsGroupAgentsPerServerNode(t *testing.T) {
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	entries := []directoryEntry{
		directoryTestEntry("agent-a", agentmodel.ChannelTask, "c1", "node-1", now.Add(-time.Minute)),
		directoryTestEntry("agent-a", agentmodel.ChannelControl, "c2", "node-1", now.Add(-time.Minute)),
		directoryTestEntry("agent-a", agentmodel.ChannelControl, "c3", "node-2", now),
		directoryTestEntry("agent-b", agentmodel.ChannelLog, "c4", "node-2", now),
	}
	other := directoryTestEntry("agent-c", agentmodel.ChannelLog, "c5", "node-1", now)
	other.TenantId = "tenant-b"
	entries = append(entries, other)

	snapshots := snapshotsFromEntries(entries, "tenant-a")
	if len(snapshots) != 3 {
		t.Fatalf("expected one row per agent and server node, got %#v", snapshots)
	}
	if snapshots[0].AgentId != "agent-a" || snapshots[0].ServerNode != "node-2" || snapshots[1].ServerNode != "node-1" {
		t.Fatalf("the newer connection of the same agent must come first, got %+v", snapshots)
	}
	if channels := snapshots[1].Channels; len(channels) != 2 || channels[0].Channel != agentmodel.ChannelControl || channels[1].Channel != agentmodel.ChannelTask {
		t.Fatalf("channels must be sorted by name, got %+v", channels)
	}
	if snapshots[2].AgentId != "agent-b" {
		t.Fatalf("agents must be sorted by ID, got %+v", snapshots)
	}
	if all := snapshotsFromEntries(entries, ""); len(all) != 4 {
		t.Fatalf("an empty tenant must list every tenant, got %d rows", len(all))
	}
}

// 停止时在给定时间内分批断开：最后一条在接近期限时才断，ctx 结束时剩下的立即断开。
func TestRegistryClosesConnectionsGradually(t *testing.T) {
	registry := NewRegistry()
	var connections []*connection
	for _, agentID := range []string{"agent-a", "agent-b", "agent-c", "agent-d"} {
		current := newConnection(nil, agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: agentID},
			agentmodel.ChannelControl, agentID, "10.0.0.1:1", 8)
		registry.Put(current)
		connections = append(connections, current)
	}
	closedAt := make(chan time.Time, len(connections))
	for _, current := range connections {
		go func(done <-chan struct{}) {
			<-done
			closedAt <- time.Now()
		}(current.done)
	}
	started := time.Now()
	registry.CloseGradually(context.Background(), 300*time.Millisecond)
	var last time.Time
	for range connections {
		if at := <-closedAt; at.After(last) {
			last = at
		}
	}
	if spread := last.Sub(started); spread < 150*time.Millisecond || spread > time.Second {
		t.Fatalf("connections must be spread over the drain period, last closed after %s", spread)
	}
	if len(registry.List("")) != 0 {
		t.Fatal("drained connections must leave the registry")
	}

	for _, agentID := range []string{"agent-e", "agent-f"} {
		registry.Put(newConnection(nil, agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: agentID},
			agentmodel.ChannelControl, agentID, "10.0.0.1:1", 8))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started = time.Now()
	registry.CloseGradually(ctx, time.Minute)
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("a finished context must close the rest at once, took %s", elapsed)
	}
}

// 分批断开用 5 秒；后台的停止等待不到 10 秒时用它的一半，保证在停止等待内断完。
func TestConnectionDrainPeriodFitsTheShutdownWait(t *testing.T) {
	for _, testCase := range []struct {
		shutdownSeconds string
		want            time.Duration
	}{{"10", 5 * time.Second}, {"30", 5 * time.Second}, {"6", 3 * time.Second}, {"1", 500 * time.Millisecond}} {
		restore := systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{
			systemconfig.AgentShutdownTimeoutSecondsKey: testCase.shutdownSeconds,
		})
		got := connectionDrainPeriod()
		restore()
		if got != testCase.want {
			t.Fatalf("shutdown wait %ss: drain period = %s, want %s", testCase.shutdownSeconds, got, testCase.want)
		}
	}
}

// 真实 Redis 上整份重写后能读回本节点的连接、带过期时间；没有连接时整份删除。
func TestConnectionDirectoryRoundTripOnRedis(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	nodeID := 2000 + snowflake.GenID()%1000
	t.Cleanup(func() { _ = clearConnectionDirectory(context.Background(), nodeID) })
	now := time.Now().UTC().Truncate(time.Millisecond)
	const agents = connectionDirectoryWriteBatch + 3
	entries := make([]directoryEntry, 0, 2*agents)
	for index := range int64(agents) {
		for _, channel := range []agentmodel.Channel{agentmodel.ChannelControl, agentmodel.ChannelTask} {
			entry := directoryTestEntry(fmt.Sprintf("agent-%d", index), channel, fmt.Sprintf("conn-%d-%s", index, channel), "node-x", now)
			entry.NodeId = index + 1
			entries = append(entries, entry)
		}
	}
	if err := writeConnectionDirectory(ctx, nodeID, entries); err != nil {
		t.Fatal(err)
	}
	requested := []int64{1, agents, agents + 1}
	read, err := readConnectionDirectory(ctx, []servernode.Node{{NodeID: nodeID, Hostname: "host-x"}}, "tenant-a", requested)
	if err != nil || len(read) != 4 {
		t.Fatalf("expected both channels of the two connected Agents, got %+v err=%v", read, err)
	}
	for _, entry := range read {
		if entry.NodeId != 1 && entry.NodeId != agents {
			t.Fatalf("only the requested Agents may be read, got %+v", entry)
		}
		if want := fmt.Sprintf("host-x #%d", nodeID); entry.ServerNode != want {
			t.Fatalf("server node name = %q, want the name and number the Server center shows: %q", entry.ServerNode, want)
		}
	}
	if other, err := readConnectionDirectory(ctx, []servernode.Node{{NodeID: nodeID, Hostname: "host-x"}}, "tenant-b", requested); err != nil || len(other) != 0 {
		t.Fatalf("another tenant must not read these connections, got %+v err=%v", other, err)
	}
	ttl, err := g.Redis().PTTL(ctx, connectionDirectoryKey(nodeID))
	if err != nil || ttl <= 0 || ttl > connectionDirectoryTTL.Milliseconds() {
		t.Fatalf("the node list must expire within %s, ttl=%dms err=%v", connectionDirectoryTTL, ttl, err)
	}
	if err = writeConnectionDirectory(ctx, nodeID, entries[:1]); err != nil {
		t.Fatal(err)
	}
	if read, _ = readConnectionDirectory(ctx, []servernode.Node{{NodeID: nodeID, Hostname: "host-x"}}, "tenant-a", requested); len(read) != 1 {
		t.Fatalf("a rewrite must replace the whole list, got %d entries", len(read))
	}
	if err = writeConnectionDirectory(ctx, nodeID, nil); err != nil {
		t.Fatal(err)
	}
	if read, _ = readConnectionDirectory(ctx, []servernode.Node{{NodeID: nodeID, Hostname: "host-x"}}, "tenant-a", requested); len(read) != 0 {
		t.Fatalf("an empty node must have no list, got %d entries", len(read))
	}
}

// 网关没启动起来时也要上报：「Server中心 → Server节点」按节点号读到没在运行和原因；没上报的节点不在结果里，停止后清掉。
func TestGatewayReportShowsWhyAGatewayIsNotRunningOnRedis(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	nodeID := 3000 + snowflake.GenID()%1000
	t.Cleanup(func() { _ = clearGatewayReport(context.Background(), nodeID) })
	service := New()
	service.gatewayEnabled, service.gatewayInitialized = true, true
	service.setGatewayStartFailure("certificate_missing")
	service.registry.Put(newConnection(nil, agentmodel.Identity{TenantId: "tenant-a", AgentType: "task", AgentId: "agent-a"},
		agentmodel.ChannelControl, "c1", "10.0.0.1:1", 8))

	if err := writeGatewayReport(ctx, nodeID, service.gatewayReport()); err != nil {
		t.Fatal(err)
	}
	reports, err := service.GatewayReports(ctx, []int64{nodeID, nodeID + 1000})
	if err != nil {
		t.Fatal(err)
	}
	if want := (agentmodel.GatewayReport{Reason: "certificate_missing", Agents: 1}); len(reports) != 1 || reports[nodeID] != want {
		t.Fatalf("reports = %+v, want only node %d with %+v", reports, nodeID, want)
	}
	if err = clearGatewayReport(ctx, nodeID); err != nil {
		t.Fatal(err)
	}
	if reports, err = service.GatewayReports(ctx, []int64{nodeID}); err != nil || len(reports) != 0 {
		t.Fatalf("a stopped gateway must leave no report, got %+v err=%v", reports, err)
	}
}

// 其他 Server 节点发来的断开通知断开本节点上这个 Agent 的全部通道，别的 Agent 不受影响。
func TestDisconnectEventClosesTheAgentOnThisNode(t *testing.T) {
	service := New()
	target := agentmodel.Identity{TenantId: "tenant-a", RuntimeEnvironmentId: 7, AgentType: "task", AgentId: "agent-a"}
	other := agentmodel.Identity{TenantId: "tenant-a", RuntimeEnvironmentId: 7, AgentType: "task", AgentId: "agent-b"}
	control := newConnection(nil, target, agentmodel.ChannelControl, "c1", "10.0.0.1:1", 8)
	report := newConnection(nil, target, agentmodel.ChannelReport, "c2", "10.0.0.1:2", 8)
	kept := newConnection(nil, other, agentmodel.ChannelControl, "c3", "10.0.0.2:1", 8)
	for _, current := range []*connection{control, report, kept} {
		service.registry.Put(current)
	}
	payload := []byte(`{"tenantId":"tenant-a","runtimeEnvironmentId":7,"agentType":"task","agentId":"agent-a"}`)
	service.handleDisconnectEvent(context.Background(), payload)
	for _, current := range []*connection{control, report} {
		select {
		case <-current.done:
		default:
			t.Fatalf("channel %s of the disconnected agent is still open", current.channel)
		}
	}
	if rows := service.registry.List("tenant-a"); len(rows) != 1 || rows[0].AgentId != "agent-b" {
		t.Fatalf("only the named agent may be disconnected, left %+v", rows)
	}
}
