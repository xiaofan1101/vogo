package jobcenter

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/clusterevent"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
)

// Agent 等任务（task 通道的长轮询）和等命令（control 通道）都是「有变化才查库」：有新的排队尝试、并发名额空出来、取消执行、
// 排空或恢复节点时，发出变化的节点唤醒本节点的等待方，并经 Redis 通知其他 Server 节点。通知可能丢（见 clusterevent），
// 所以等待方还按 agentPollFallbackInterval、AgentCommandRecheckInterval 定时自己查一次。
const (
	agentWakeChannel = "vogo:job-center:agent-wake"
	// agentWakePublishTimeout 是发一条节点间通知的最长时间，Redis 故障时不让通知一直积压。
	agentWakePublishTimeout = 2 * time.Second
)

type agentWakeKind string

const (
	agentWakeAssignment agentWakeKind = "assignment"
	agentWakeCommand    agentWakeKind = "command"
)

// agentWakeTopic 是一类变化：任务按运行环境通知；命令按租户通知，RuntimeEnvironmentId 为 0。
type agentWakeTopic struct {
	Kind                 agentWakeKind `json:"kind"`
	TenantId             string        `json:"tenantId"`
	RuntimeEnvironmentId int64         `json:"runtimeEnvironmentId,omitempty"`
}

func assignmentTopic(tenantID string, environmentID int64) agentWakeTopic {
	return agentWakeTopic{Kind: agentWakeAssignment, TenantId: tenantID, RuntimeEnvironmentId: environmentID}
}

func commandTopic(tenantID string) agentWakeTopic {
	return agentWakeTopic{Kind: agentWakeCommand, TenantId: tenantID}
}

// agentWakeHub 记着本节点上的等待方，和还没发给其他节点的通知。零值可用。
type agentWakeHub struct {
	mu      sync.Mutex
	waiters map[agentWakeTopic]map[chan struct{}]struct{}
	// outbox 是待发给其他节点的通知，同一类变化在发出前只留一条：调度一轮建很多执行时不会每个执行发一条。
	outbox      map[agentWakeTopic]struct{}
	outboxReady chan struct{}
}

// watch 登记一个等待方。返回的通道最多积一次唤醒，登记之后发生的变化不会漏；用完要调用返回的函数取消登记。
func (h *agentWakeHub) watch(topic agentWakeTopic) (<-chan struct{}, func()) {
	wake := make(chan struct{}, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.waiters == nil {
		h.waiters = make(map[agentWakeTopic]map[chan struct{}]struct{})
	}
	if h.waiters[topic] == nil {
		h.waiters[topic] = make(map[chan struct{}]struct{})
	}
	h.waiters[topic][wake] = struct{}{}
	return wake, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.waiters[topic], wake)
		if len(h.waiters[topic]) == 0 {
			delete(h.waiters, topic)
		}
	}
}

func (h *agentWakeHub) wake(topic agentWakeTopic) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for wake := range h.waiters[topic] {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// ready 返回有待发通知时可读的通道。
func (h *agentWakeHub) ready() chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.outboxReady == nil {
		h.outboxReady = make(chan struct{}, 1)
	}
	return h.outboxReady
}

func (h *agentWakeHub) queue(topic agentWakeTopic) {
	ready := h.ready()
	h.mu.Lock()
	if h.outbox == nil {
		h.outbox = make(map[agentWakeTopic]struct{})
	}
	h.outbox[topic] = struct{}{}
	h.mu.Unlock()
	select {
	case ready <- struct{}{}:
	default:
	}
}

func (h *agentWakeHub) takeOutbox() map[agentWakeTopic]struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	topics := h.outbox
	h.outbox = nil
	return topics
}

// notifyAgents 在当前事务提交后唤醒等待方：提交前唤醒的话，等待方查不到还没提交的变化。
func (s *Service) notifyAgents(ctx context.Context, topics ...agentWakeTopic) {
	tenancy.AfterCommit(ctx, func(context.Context) {
		for _, topic := range topics {
			s.agentWakes.wake(topic)
			s.agentWakes.queue(topic)
		}
	})
}

// NotifyAgentCommands 在管理员排空或恢复节点后，让这个租户的 control 通道马上重查命令。
func (s *Service) NotifyAgentCommands(ctx context.Context, tenantID string) {
	s.notifyAgents(ctx, commandTopic(tenantID))
}

// WatchAgentCommands 登记一条 control 通道；命令可能有变化时返回的通道可读，连接结束时调用返回的函数。
func (s *Service) WatchAgentCommands(tenantID string) (<-chan struct{}, func()) {
	return s.agentWakes.watch(commandTopic(tenantID))
}

// agentWakePublishLoop 把待发的通知发给其他 Server 节点。单独一个循环：Redis 故障时不拖住建执行、上报完成的请求和调度。
// 连续失败只在第一次和恢复时记日志；没发出去的不重发，其他节点上的等待方按兜底间隔自己会查到。
func (s *Service) agentWakePublishLoop(ctx context.Context) {
	failing := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.agentWakes.ready():
		}
		for topic := range s.agentWakes.takeOutbox() {
			publishCtx, cancel := context.WithTimeout(ctx, agentWakePublishTimeout)
			err := clusterevent.Publish(publishCtx, agentWakeChannel, topic)
			cancel()
			switch {
			case err != nil && !failing:
				failing = true
				g.Log().Warningf(ctx, "通知其他节点唤醒 Agent 失败，其他节点上的 Agent 改为按间隔自己查 error=%s", safelog.DiagnosticError(err))
			case err == nil && failing:
				failing = false
				g.Log().Infof(ctx, "通知其他节点唤醒 Agent 已恢复")
			}
		}
	}
}

func (s *Service) handleAgentWakeEvent(ctx context.Context, payload json.RawMessage) {
	var topic agentWakeTopic
	if err := json.Unmarshal(payload, &topic); err != nil || topic.TenantId == "" {
		g.Log().Warningf(ctx, "唤醒 Agent 的通知格式不正确，已忽略")
		return
	}
	s.agentWakes.wake(topic)
}
