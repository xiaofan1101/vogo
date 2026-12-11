package agentmanager

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// 连接目录：每个 Server 节点把本节点 Agent 网关上的全部通道连接写进 Redis 的一个哈希，管理页把各节点的合起来看
// （设计见 docs/vogo/design/2026-12-12-agent-gateway-multi-node.md 第 5.1 节）。本进程的 Registry 仍负责收发和断开，
// Redis 里的只是给人看的副本。
const (
	// connectionDirectoryKeyPrefix 后面是 Server 节点号（server_node_lease.node_id）。
	connectionDirectoryKeyPrefix = "vogo:agent-manager:connections:"
	// connectionDirectoryStagingKeyPrefix 是整份重写时先写的临时键，写完改名成正式键，读的一方不会读到写了一半的清单。
	connectionDirectoryStagingKeyPrefix = "vogo:agent-manager:connections-staging:"
	// connectionDirectoryRefreshInterval 是每个节点整份重写一次本节点连接清单的间隔（用户 2026-12-12 定）。
	// 新建立和已断开的连接最多这么久后在管理页上出现或消失。
	connectionDirectoryRefreshInterval = 5 * time.Second
	// connectionDirectoryTTL 是节点连接清单的过期时间：3 次刷新，连续两次写失败也不误删；节点崩溃后最多这么久从管理页消失。
	connectionDirectoryTTL = 3 * connectionDirectoryRefreshInterval
	// connectionDirectoryWriteBatch 是整份重写时一条 HSET 最多写的连接数。
	connectionDirectoryWriteBatch = 500
	// connectionDirectoryWriteTimeout 是一次整份重写的最长时间，远小于刷新间隔。
	connectionDirectoryWriteTimeout = 3 * time.Second
	// channelsPerAgent 是任务 Agent 的通道数，只用来预估条目数。
	channelsPerAgent = 6
)

// directoryEntry 是连接目录里的一条通道连接。不含令牌、证书原文或任何密钥。
type directoryEntry struct {
	TenantId               string             `json:"tenantId"`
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
	ServerNode             string             `json:"serverNode"`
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
				TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
				EnvironmentCode: identity.EnvironmentCode, AgentType: identity.AgentType, MachineId: identity.MachineId,
				AgentId: identity.AgentId, CertificateSubject: identity.CertificateSubject,
				CertificateFingerprint: identity.CertificateFingerprint, Channel: current.channel,
				ConnectionId: current.id, ConnectedAt: current.connected, LastSeenAt: current.lastSeenAt(),
				RemoteAddress: current.remoteAddr, ServerNode: r.serverNode,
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
				TenantId: entry.TenantId, AgentType: entry.AgentType, MachineId: entry.MachineId, AgentId: entry.AgentId,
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
	for start := 0; start < len(entries); start += connectionDirectoryWriteBatch {
		end := min(start+connectionDirectoryWriteBatch, len(entries))
		fields := make(map[string]any, end-start)
		for _, entry := range entries[start:end] {
			value, marshalErr := json.Marshal(entry)
			if marshalErr != nil {
				return marshalErr
			}
			fields[entry.ConnectionId] = string(value)
		}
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

// readConnectionDirectory 读出几个节点的连接清单；读不出来的条目（格式不对）跳过。
func readConnectionDirectory(ctx context.Context, nodeIDs []int64) ([]directoryEntry, error) {
	client, err := directoryRedis()
	if err != nil {
		return nil, err
	}
	entries := make([]directoryEntry, 0)
	for _, nodeID := range nodeIDs {
		value, err := client.HGetAll(ctx, connectionDirectoryKey(nodeID))
		if err != nil {
			return nil, err
		}
		for _, raw := range value.MapStrStr() {
			var entry directoryEntry
			if json.Unmarshal([]byte(raw), &entry) != nil || entry.ConnectionId == "" {
				continue
			}
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// liveServerNodeIDs 返回租约有效的 Server 节点号：租约过期的节点（已停止或崩溃）即使清单还没过期也不再显示。
func liveServerNodeIDs(ctx context.Context) ([]int64, error) {
	columns := dao.ServerNodeLease.Columns()
	var rows []entity.ServerNodeLease
	if err := pgmodel.Public(ctx, dao.ServerNodeLease).Fields(columns.NodeId).
		Where(columns.LeaseUntil + " > NOW()").OrderAsc(columns.NodeId).Scan(&rows); err != nil {
		return nil, err
	}
	nodeIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		nodeIDs = append(nodeIDs, int64(row.NodeId))
	}
	return nodeIDs, nil
}

// connectionDirectoryLoop 每隔 connectionDirectoryRefreshInterval 把本节点的连接整份重写进 Redis，直到网关停止。
// 连续失败只在第一次和恢复时记日志，Redis 故障期间不每 5 秒刷一条。
func (s *Service) connectionDirectoryLoop(ctx context.Context, done <-chan struct{}) {
	ticker := time.NewTicker(connectionDirectoryRefreshInterval)
	defer ticker.Stop()
	failing := false
	refresh := func() {
		writeCtx, cancel := context.WithTimeout(ctx, connectionDirectoryWriteTimeout)
		defer cancel()
		err := writeConnectionDirectory(writeCtx, snowflake.NodeID(), s.registry.directoryEntries())
		switch {
		case err != nil && !failing:
			failing = true
			g.Log().Warningf(ctx, "Agent 连接目录写入 Redis 失败，管理页暂时看不到本节点的连接 node=%d error=%s",
				snowflake.NodeID(), agentManagerLogDetail(err))
		case err == nil && failing:
			failing = false
			g.Log().Infof(ctx, "Agent 连接目录写入 Redis 已恢复 node=%d", snowflake.NodeID())
		}
	}
	refresh()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			refresh()
		}
	}
}
