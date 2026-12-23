package agentmanager

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/utility/snowflake"
)

// 连接目录：每个 Server 节点把本节点 Agent 网关上的全部通道连接写进 Redis 的一个哈希，一个 Agent 一个字段（见
// connectionDirectoryField），管理页只取当前这一页 Agent 的字段，再把各节点的合起来看
// （设计见 docs/vogo/design/2026-12-12-agent-gateway-multi-node.md 第 5.1 节）。本进程的 Registry 仍负责收发和断开，
// Redis 里的只是给人看的副本。
const (
	// connectionDirectoryKeyPrefix 后面是 Server 节点号（server_node.node_id）。
	connectionDirectoryKeyPrefix = "vogo:agent-manager:connections:"
	// connectionDirectoryStagingKeyPrefix 是整份重写时先写的临时键，写完改名成正式键，读的一方不会读到写了一半的清单。
	connectionDirectoryStagingKeyPrefix = "vogo:agent-manager:connections-staging:"
	// connectionDirectoryRefreshInterval 是每个节点整份重写一次本节点连接清单的间隔（用户 2026-12-12 定）。
	// 新建立和已断开的连接最多这么久后在管理页上出现或消失。
	connectionDirectoryRefreshInterval = 5 * time.Second
	// connectionDirectoryTTL 是节点连接清单的过期时间：3 次刷新，连续两次写失败也不误删；节点崩溃后最多这么久从管理页消失。
	connectionDirectoryTTL = 3 * connectionDirectoryRefreshInterval
	// connectionDirectoryWriteBatch 是整份重写时一条 HSET 最多写的 Agent 数。
	connectionDirectoryWriteBatch = 500
	// connectionDirectoryWriteTimeout 是一次整份重写的最长时间，远小于刷新间隔。
	connectionDirectoryWriteTimeout = 3 * time.Second
	// channelsPerAgent 是任务 Agent 的通道数，只用来预估条目数。
	channelsPerAgent = 6
)

// directoryEntry 是连接目录里的一条通道连接。不含令牌、证书原文或任何密钥。
type directoryEntry struct {
	TenantId               string             `json:"tenantId"`
	NodeId                 int64              `json:"nodeId"`
	RuntimeEnvironmentId   int64              `json:"runtimeEnvironmentId"`
	EnvironmentCode        string             `json:"environmentCode"`
	AgentType              string             `json:"agentType"`
	MachineId              string             `json:"machineId"`
	AgentId                string             `json:"agentId"`
	CertificateSubject     string             `json:"certificateSubject,omitempty"`
	CertificateFingerprint string             `json:"certificateFingerprint,omitempty"`
	Channel                agentmodel.Channel `json:"channel"`
	ConnectionId           string             `json:"connectionId"`
	ConnectedAt            time.Time          `json:"connectedAt"`
	LastSeenAt             time.Time          `json:"lastSeenAt"`
	RemoteAddress          string             `json:"remoteAddress"`
	// ServerNode 读出时才填，见 readConnectionDirectory。
	ServerNode string `json:"-"`
}

// directoryEntries 返回本节点全部通道连接的目录条目。
func (r *Registry) directoryEntries() []directoryEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entries := make([]directoryEntry, 0, len(r.agents)*channelsPerAgent)
	for _, channels := range r.agents {
		for _, current := range channels {
			identity := current.identity
			entries = append(entries, directoryEntry{
				TenantId: identity.TenantId, NodeId: identity.AgentRecordId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
				EnvironmentCode: identity.EnvironmentCode, AgentType: identity.AgentType, MachineId: identity.MachineId,
				AgentId: identity.AgentId, CertificateSubject: identity.CertificateSubject,
				CertificateFingerprint: identity.CertificateFingerprint, Channel: current.channel,
				ConnectionId: current.id, ConnectedAt: current.connected, LastSeenAt: current.lastSeenAt(),
				RemoteAddress: current.remoteAddr,
			})
		}
	}
	return entries
}

type snapshotKey struct {
	tenantID      string
	environmentID int64
	agentType     string
	agentID       string
	serverNode    string
}

// snapshotsFromEntries 把目录条目按「Agent + Server 节点」合并成管理页的一行；tenantID 不为空时只取这个租户的。
// 同一 Agent 的通道连在不同节点上时分成几行；同一通道在两个节点上各有一条（旧连接还没超时）时两行都在，新连接的排前面。
func snapshotsFromEntries(entries []directoryEntry, tenantID string) []agentmodel.ConnectionSnapshot {
	grouped := make(map[snapshotKey]*agentmodel.ConnectionSnapshot)
	newest := make(map[snapshotKey]time.Time)
	for _, entry := range entries {
		if tenantID != "" && entry.TenantId != tenantID {
			continue
		}
		key := snapshotKey{entry.TenantId, entry.RuntimeEnvironmentId, entry.AgentType, entry.AgentId, entry.ServerNode}
		snapshot := grouped[key]
		if snapshot == nil {
			snapshot = &agentmodel.ConnectionSnapshot{
				TenantId: entry.TenantId, NodeId: entry.NodeId, AgentType: entry.AgentType, MachineId: entry.MachineId, AgentId: entry.AgentId,
				RuntimeEnvironmentId: entry.RuntimeEnvironmentId, EnvironmentCode: entry.EnvironmentCode,
				CertificateSubject: entry.CertificateSubject, CertificateFingerprint: entry.CertificateFingerprint,
				ProtocolVersion: agentmodel.ProtocolVersion, ServerNode: entry.ServerNode,
			}
			grouped[key] = snapshot
		}
		snapshot.Channels = append(snapshot.Channels, agentmodel.ChannelSnapshot{
			Channel: entry.Channel, Connected: true, ConnectionId: entry.ConnectionId, ConnectedAt: entry.ConnectedAt,
			LastSeenAt: entry.LastSeenAt, RemoteAddress: entry.RemoteAddress,
		})
		if entry.ConnectedAt.After(newest[key]) {
			newest[key] = entry.ConnectedAt
		}
	}
	result := make([]agentmodel.ConnectionSnapshot, 0, len(grouped))
	keys := make([]snapshotKey, 0, len(grouped))
	for key, snapshot := range grouped {
		sort.Slice(snapshot.Channels, func(i, j int) bool {
			if snapshot.Channels[i].Channel != snapshot.Channels[j].Channel {
				return snapshot.Channels[i].Channel < snapshot.Channels[j].Channel
			}
			return snapshot.Channels[i].ConnectedAt.After(snapshot.Channels[j].ConnectedAt)
		})
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		switch {
		case a.tenantID != b.tenantID:
			return a.tenantID < b.tenantID
		case a.agentType != b.agentType:
			return a.agentType < b.agentType
		case a.environmentID != b.environmentID:
			return a.environmentID < b.environmentID
		case a.agentID != b.agentID:
			return a.agentID < b.agentID
		case !newest[a].Equal(newest[b]):
			return newest[a].After(newest[b])
		default:
			return a.serverNode < b.serverNode
		}
	})
	for _, key := range keys {
		result = append(result, *grouped[key])
	}
	return result
}

func connectionDirectoryKey(nodeID int64) string {
	return connectionDirectoryKeyPrefix + strconv.FormatInt(nodeID, 10)
}

// connectionDirectoryField 是一个 Agent 在哈希里的字段名；agentNodeID 是它的节点记录编号（agent_node.id）。
func connectionDirectoryField(tenantID string, agentNodeID int64) string {
	return tenantID + ":" + strconv.FormatInt(agentNodeID, 10)
}

// directoryRedis 取默认 Redis；没有 Redis 配置时 GoFrame 会 panic，这里当作 Redis 不可用。
func directoryRedis() (client *gredis.Redis, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			client, err = nil, errConnectionDirectoryUnavailable
		}
	}()
	return g.Redis(), nil
}

var errConnectionDirectoryUnavailable = inputerror.New(consts.CodeRedisError, "agent.connection_directory_unavailable")

// writeConnectionDirectory 整份重写一个节点的连接清单：先写临时键、设过期时间，再改名成正式键；没有连接时删掉正式键。
func writeConnectionDirectory(ctx context.Context, nodeID int64, entries []directoryEntry) error {
	client, err := directoryRedis()
	if err != nil {
		return err
	}
	key := connectionDirectoryKey(nodeID)
	if len(entries) == 0 {
		_, err = client.Del(ctx, key)
		return err
	}
	staging := connectionDirectoryStagingKeyPrefix + strconv.FormatInt(nodeID, 10)
	if _, err = client.Del(ctx, staging); err != nil {
		return err
	}
	byAgent := make(map[string][]directoryEntry)
	for _, entry := range entries {
		field := connectionDirectoryField(entry.TenantId, entry.NodeId)
		byAgent[field] = append(byAgent[field], entry)
	}
	fields := make(map[string]any, min(len(byAgent), connectionDirectoryWriteBatch))
	for field, connections := range byAgent {
		value, marshalErr := json.Marshal(connections)
		if marshalErr != nil {
			return marshalErr
		}
		fields[field] = string(value)
		if len(fields) < connectionDirectoryWriteBatch {
			continue
		}
		if _, err = client.HSet(ctx, staging, fields); err != nil {
			return err
		}
		fields = make(map[string]any, connectionDirectoryWriteBatch)
	}
	if len(fields) > 0 {
		if _, err = client.HSet(ctx, staging, fields); err != nil {
			return err
		}
	}
	if _, err = client.PExpire(ctx, staging, connectionDirectoryTTL.Milliseconds()); err != nil {
		return err
	}
	return client.Rename(ctx, staging, key)
}

// clearConnectionDirectory 删除一个节点的连接清单（网关停止时），管理页不用等它过期。
func clearConnectionDirectory(ctx context.Context, nodeID int64) error {
	client, err := directoryRedis()
	if err != nil {
		return err
	}
	_, err = client.Del(ctx, connectionDirectoryKey(nodeID))
	return err
}

// readConnectionDirectory 从几个 Server 节点的连接清单里读出一个租户的几个 Agent（agentNodeIDs 是 agent_node.id）的连接，
// 不把整份清单读回来；读不出来的条目（格式不对）跳过。
// Server 节点名在这里按节点表补上，与「Server中心 → Server节点」显示的名称和节点号一致。
func readConnectionDirectory(ctx context.Context, serverNodes []servernode.Node, tenantID string, agentNodeIDs []int64) ([]directoryEntry, error) {
	entries := make([]directoryEntry, 0, len(agentNodeIDs)*channelsPerAgent)
	if len(agentNodeIDs) == 0 {
		return entries, nil
	}
	client, err := directoryRedis()
	if err != nil {
		return nil, err
	}
	fields := make([]string, 0, len(agentNodeIDs))
	for _, id := range agentNodeIDs {
		fields = append(fields, connectionDirectoryField(tenantID, id))
	}
	for _, serverNode := range serverNodes {
		values, err := client.HMGet(ctx, connectionDirectoryKey(serverNode.NodeID), fields...)
		if err != nil {
			return nil, err
		}
		for _, value := range values {
			var connections []directoryEntry
			if value.IsNil() || json.Unmarshal(value.Bytes(), &connections) != nil {
				continue
			}
			for _, entry := range connections {
				entry.ServerNode = serverNode.Label()
				entries = append(entries, entry)
			}
		}
	}
	return entries, nil
}

// gatewayReportLoop 每隔 connectionDirectoryRefreshInterval 上报本节点的网关状态，并把本节点的连接整份重写进 Redis，
// 直到网关停止。网关没启动起来（没配证书、端口被占用）或在配置里停用时也照常上报状态，「Server中心 → Server节点」要看得到。
// 连续失败只在第一次和恢复时记日志，Redis 故障期间不每 5 秒刷一条。
func (s *Service) gatewayReportLoop(ctx context.Context, done <-chan struct{}) {
	ticker := time.NewTicker(connectionDirectoryRefreshInterval)
	defer ticker.Stop()
	failing := false
	report := func() {
		writeCtx, cancel := context.WithTimeout(ctx, connectionDirectoryWriteTimeout)
		defer cancel()
		nodeID := snowflake.NodeID()
		err := errors.Join(
			writeGatewayReport(writeCtx, nodeID, s.gatewayReport()),
			writeConnectionDirectory(writeCtx, nodeID, s.registry.directoryEntries()),
		)
		switch {
		case err != nil && ctx.Err() == nil && !failing:
			failing = true
			g.Log().Warningf(ctx, "Agent 网关状态和连接目录写入 Redis 失败，管理页暂时看不到本节点的网关和连接 node=%d error=%s",
				nodeID, agentManagerLogDetail(err))
		case err == nil && failing:
			failing = false
			g.Log().Infof(ctx, "Agent 网关状态和连接目录写入 Redis 已恢复 node=%d", nodeID)
		}
	}
	report()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			report()
		}
	}
}
