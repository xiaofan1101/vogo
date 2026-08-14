package agentmanager

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gorilla/websocket"

	agentmodel "vogo/internal/model/agentmanager"
)

var (
	errConnectionUnavailable = errors.New("Agent 通道未连接")
	errWriteQueueFull        = errors.New("Agent 通道写队列已满")
)

type connection struct {
	id         string
	identity   agentmodel.Identity
	channel    agentmodel.Channel
	remoteAddr string
	connected  time.Time
	lastSeen   atomic.Int64
	ws         *websocket.Conn
	send       chan agentmodel.Envelope
	done       chan struct{}
	closeOnce  sync.Once
}

func newConnection(ws *websocket.Conn, identity agentmodel.Identity, channel agentmodel.Channel, id, remoteAddr string, queueSize int) *connection {
	connected := time.Now().UTC()
	result := &connection{
		id: id, identity: identity, channel: channel, remoteAddr: remoteAddr, connected: connected,
		ws: ws, send: make(chan agentmodel.Envelope, queueSize), done: make(chan struct{}),
	}
	result.lastSeen.Store(connected.UnixNano())
	return result
}

func (c *connection) touch(value time.Time) {
	c.lastSeen.Store(value.UTC().UnixNano())
}

func (c *connection) lastSeenAt() time.Time {
	return time.Unix(0, c.lastSeen.Load()).UTC()
}

func (c *connection) enqueue(envelope agentmodel.Envelope) error {
	select {
	case <-c.done:
		return errConnectionUnavailable
	default:
	}
	select {
	case c.send <- envelope:
		return nil
	default:
		return errWriteQueueFull
	}
}

func (c *connection) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		if c.ws != nil {
			if err := c.ws.Close(); err != nil {
				g.Log().Warningf(context.Background(), "Agent WSS 连接关闭失败 tenant=%s environment=%s type=%s agent=%s channel=%s connection=%s error=%s",
					safeLogValue(c.identity.TenantId), safeLogValue(c.identity.EnvironmentCode), safeLogValue(c.identity.AgentType),
					safeLogValue(c.identity.AgentId), c.channel, safeLogValue(c.id), agentManagerLogDetail(err))
			}
		}
	})
}

type registryKey struct {
	tenantId      string
	environmentId int64
	typeName      string
	agentId       string
}

type Registry struct {
	mu         sync.RWMutex
	serverNode string
	agents     map[registryKey]map[agentmodel.Channel]*connection
}

func NewRegistry(serverNode string) *Registry {
	return &Registry{serverNode: serverNode, agents: make(map[registryKey]map[agentmodel.Channel]*connection)}
}

func keyFor(identity agentmodel.Identity) registryKey {
	return registryKey{tenantId: identity.TenantId, environmentId: identity.RuntimeEnvironmentId, typeName: identity.AgentType, agentId: identity.AgentId}
}

func (r *Registry) Put(current *connection) *connection {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := keyFor(current.identity)
	channels := r.agents[key]
	if channels == nil {
		channels = make(map[agentmodel.Channel]*connection)
		r.agents[key] = channels
	}
	replaced := channels[current.channel]
	channels[current.channel] = current
	return replaced
}

func (r *Registry) Remove(identity agentmodel.Identity, channel agentmodel.Channel, connectionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := keyFor(identity)
	channels := r.agents[key]
	if channels == nil {
		return
	}
	current := channels[channel]
	if current == nil || current.id != connectionID {
		return
	}
	delete(channels, channel)
	if len(channels) == 0 {
		delete(r.agents, key)
	}
}

func (r *Registry) Send(identity agentmodel.Identity, channel agentmodel.Channel, envelope agentmodel.Envelope) error {
	r.mu.RLock()
	connection := r.agents[keyFor(identity)][channel]
	r.mu.RUnlock()
	if connection == nil {
		return errConnectionUnavailable
	}
	return connection.enqueue(envelope)
}

func (r *Registry) List(tenantID string) []agentmodel.ConnectionSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]agentmodel.ConnectionSnapshot, 0, len(r.agents))
	for key, channels := range r.agents {
		if tenantID != "" && key.tenantId != tenantID {
			continue
		}
		var identity agentmodel.Identity
		for _, current := range channels {
			identity = current.identity
			break
		}
		snapshot := agentmodel.ConnectionSnapshot{
			TenantId: identity.TenantId, AgentType: identity.AgentType, MachineId: identity.MachineId, AgentId: identity.AgentId,
			RuntimeEnvironmentId: identity.RuntimeEnvironmentId, EnvironmentCode: identity.EnvironmentCode,
			CertificateSubject:     identity.CertificateSubject,
			CertificateFingerprint: identity.CertificateFingerprint,
			ProtocolVersion:        agentmodel.ProtocolVersion, ServerNode: r.serverNode,
			Channels: make([]agentmodel.ChannelSnapshot, 0, len(channels)),
		}
		for _, current := range channels {
			snapshot.Channels = append(snapshot.Channels, agentmodel.ChannelSnapshot{
				Channel: current.channel, Connected: true, ConnectionId: current.id, ConnectedAt: current.connected,
				LastSeenAt: current.lastSeenAt(), RemoteAddress: current.remoteAddr,
			})
		}
		sort.Slice(snapshot.Channels, func(i, j int) bool { return snapshot.Channels[i].Channel < snapshot.Channels[j].Channel })
		result = append(result, snapshot)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].TenantId != result[j].TenantId {
			return result[i].TenantId < result[j].TenantId
		}
		if result[i].AgentType != result[j].AgentType {
			return result[i].AgentType < result[j].AgentType
		}
		if result[i].RuntimeEnvironmentId != result[j].RuntimeEnvironmentId {
			return result[i].RuntimeEnvironmentId < result[j].RuntimeEnvironmentId
		}
		return result[i].AgentId < result[j].AgentId
	})
	return result
}

func (r *Registry) Disconnect(tenantID string, environmentID int64, agentType, agentID string) {
	r.mu.Lock()
	key := registryKey{tenantId: tenantID, environmentId: environmentID, typeName: agentType, agentId: agentID}
	channels := r.agents[key]
	delete(r.agents, key)
	r.mu.Unlock()
	for _, current := range channels {
		current.close()
	}
}

func (r *Registry) Snapshots(tenantID string) []agentmodel.ConnectionSnapshot {
	return r.List(tenantID)
}

func (r *Registry) CloseAll() {
	r.mu.Lock()
	connections := make([]*connection, 0)
	for _, channels := range r.agents {
		for _, current := range channels {
			connections = append(connections, current)
		}
	}
	r.agents = make(map[registryKey]map[agentmodel.Channel]*connection)
	r.mu.Unlock()
	for _, current := range connections {
		current.close()
	}
}
