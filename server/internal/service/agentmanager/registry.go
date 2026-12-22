package agentmanager

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gorilla/websocket"

	agentmodel "vogo/internal/model/agentmanager"
)

// 两个报错都以产品名 Agent 开头，不改成小写。
var (
	//lint:ignore ST1005 以产品名开头
	errConnectionUnavailable = errors.New("Agent 通道未连接")
	//lint:ignore ST1005 以产品名开头
	errWriteQueueFull = errors.New("Agent 通道写队列已满")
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
	mu     sync.RWMutex
	agents map[registryKey]map[agentmodel.Channel]*connection
}

func NewRegistry() *Registry {
	return &Registry{agents: make(map[registryKey]map[agentmodel.Channel]*connection)}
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

// List 返回本节点上的连接，按 Agent 合并成管理页的行。
func (r *Registry) List(tenantID string) []agentmodel.ConnectionSnapshot {
	return snapshotsFromEntries(r.directoryEntries(), tenantID)
}

// AgentCount 是连在本节点上的 Agent 数；一个 Agent 有几条通道只算一个。
func (r *Registry) AgentCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.agents)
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

// connectionDrainSteps 是分批断开时分成的批数：连接很多时每批断开一部分，不为每条连接各开一个定时器。
const connectionDrainSteps = 50

// CloseGradually 把全部连接在 period 内分批断开（按 Agent 依次排列，同一 Agent 的通道挨着断开）；ctx 结束时把剩下的立即断开。
func (r *Registry) CloseGradually(ctx context.Context, period time.Duration) {
	r.mu.Lock()
	connections := make([]*connection, 0)
	for _, channels := range r.agents {
		for _, current := range channels {
			connections = append(connections, current)
		}
	}
	r.agents = make(map[registryKey]map[agentmodel.Channel]*connection)
	r.mu.Unlock()
	if len(connections) == 0 {
		return
	}
	steps := min(connectionDrainSteps, len(connections))
	interval := period / time.Duration(steps)
	for step := 0; step < steps; step++ {
		from, to := step*len(connections)/steps, (step+1)*len(connections)/steps
		for _, current := range connections[from:to] {
			current.close()
		}
		if step == steps-1 || interval <= 0 {
			continue
		}
		select {
		case <-ctx.Done():
			for _, current := range connections[to:] {
				current.close()
			}
			return
		case <-time.After(interval):
		}
	}
}
