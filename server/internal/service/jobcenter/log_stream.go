package jobcenter

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/clusterevent"
	"vogo/internal/library/safelog"

	systemaccess "vogo/internal/service/system/access"
)

const (
	// 每个账号在本进程内最多保持的执行日志推送连接（多个标签页、窗口共用）。
	maxExecutionLogStreamsPerUser = 5
	// 每个租户在本进程内最多保持的执行日志推送连接，一个租户占不满整个进程的名额。
	maxExecutionLogStreamsPerTenant = 50
	// 本进程执行日志推送连接总数上限：每条连接占一个 goroutine，每次心跳还要复核一次会话。
	maxExecutionLogStreams = 500
)

type executionLogSubscriptionKey struct {
	tenantId    string
	executionId int64
}

// executionLogHub 登记本进程的执行日志推送连接，并按账号、租户和进程限制连接数。零值的上限取默认值。
type executionLogHub struct {
	mu           sync.Mutex
	subscribers  map[executionLogSubscriptionKey]map[chan struct{}]struct{}
	perUser      map[string]int
	perTenant    map[string]int
	total        int
	maxPerUser   int
	maxPerTenant int
	maxTotal     int
}

func executionLogUserKey(tenantId string, userId int64) string {
	return fmt.Sprintf("%s:%d", tenantId, userId)
}

func (h *executionLogHub) limits() (perUser, perTenant, total int) {
	perUser, perTenant, total = h.maxPerUser, h.maxPerTenant, h.maxTotal
	if perUser <= 0 {
		perUser = maxExecutionLogStreamsPerUser
	}
	if perTenant <= 0 {
		perTenant = maxExecutionLogStreamsPerTenant
	}
	if total <= 0 {
		total = maxExecutionLogStreams
	}
	return perUser, perTenant, total
}

// subscribe 登记一条推送连接；账号、租户或本进程的连接数到上限时直接拒绝。返回的取消函数可重复调用，只归还一次名额。
func (h *executionLogHub) subscribe(tenantId string, userId, executionId int64) (<-chan struct{}, func(), error) {
	userKey := executionLogUserKey(tenantId, userId)
	maxPerUser, maxPerTenant, maxTotal := h.limits()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.perUser[userKey] >= maxPerUser {
		return nil, nil, inputError("job.log_stream_too_many")
	}
	if h.perTenant[tenantId] >= maxPerTenant || h.total >= maxTotal {
		return nil, nil, inputError("job.log_stream_busy")
	}
	if h.subscribers == nil {
		h.subscribers = make(map[executionLogSubscriptionKey]map[chan struct{}]struct{})
		h.perUser = make(map[string]int)
		h.perTenant = make(map[string]int)
	}
	key := executionLogSubscriptionKey{tenantId: tenantId, executionId: executionId}
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan struct{}]struct{})
	}
	events := make(chan struct{}, 1)
	h.subscribers[key][events] = struct{}{}
	h.perUser[userKey]++
	h.perTenant[tenantId]++
	h.total++
	var once sync.Once
	return events, func() { once.Do(func() { h.unsubscribe(key, userKey, events) }) }, nil
}

func (h *executionLogHub) unsubscribe(key executionLogSubscriptionKey, userKey string, events chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subscribers[key], events)
	if len(h.subscribers[key]) == 0 {
		delete(h.subscribers, key)
	}
	if h.perUser[userKey]--; h.perUser[userKey] <= 0 {
		delete(h.perUser, userKey)
	}
	if h.perTenant[key.tenantId]--; h.perTenant[key.tenantId] <= 0 {
		delete(h.perTenant, key.tenantId)
	}
	h.total--
}

func (h *executionLogHub) notify(tenantId string, executionId int64) {
	key := executionLogSubscriptionKey{tenantId: tenantId, executionId: executionId}
	h.mu.Lock()
	defer h.mu.Unlock()
	for events := range h.subscribers[key] {
		select {
		case events <- struct{}{}:
		default:
		}
	}
}

func (s *Service) subscribeExecutionLogs(tenantId string, userId, executionId int64) (<-chan struct{}, func(), error) {
	return s.logStreams.subscribe(tenantId, userId, executionId)
}

// executionLogChannel 是「某次执行有新日志」的节点间通知：Agent 的日志通道和管理员看日志的推送连接可能在不同的
// Server 节点上。通知丢了只影响页面自动刷新，日志内容在库里，手动刷新就能看到。
const executionLogChannel = "vogo:job-center:execution-log"

type executionLogEvent struct {
	TenantId    string `json:"tenantId"`
	ExecutionId int64  `json:"executionId"`
}

// notifyExecutionLogs 通知本节点和其他 Server 节点上看这次执行日志的推送连接重新拉取。
func (s *Service) notifyExecutionLogs(ctx context.Context, tenantId string, executionId int64) {
	s.logStreams.notify(tenantId, executionId)
	if err := clusterevent.Publish(ctx, executionLogChannel, executionLogEvent{TenantId: tenantId, ExecutionId: executionId}); err != nil {
		g.Log().Warningf(ctx, "通知其他节点刷新执行日志失败 tenant=%s execution=%d error=%s", tenantId, executionId, safelog.DiagnosticError(err))
	}
}

// handleExecutionLogEvent 把其他节点收到的日志通知转给本节点的推送连接。
func (s *Service) handleExecutionLogEvent(ctx context.Context, payload json.RawMessage) {
	var event executionLogEvent
	if err := json.Unmarshal(payload, &event); err != nil || event.TenantId == "" || event.ExecutionId <= 0 {
		g.Log().Warningf(ctx, "执行日志通知格式不正确，已忽略")
		return
	}
	s.logStreams.notify(event.TenantId, event.ExecutionId)
}

// SubscribeExecutionLogs authorizes the current administrator before opening a
// long-lived stream. The stream itself holds no database transaction; the
// number of streams is limited per account, per tenant and per process.
func (s *Service) SubscribeExecutionLogs(ctx context.Context, executionId int64) (<-chan struct{}, func(), error) {
	if executionId <= 0 {
		return nil, nil, inputError("job.execution_id_required")
	}
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	err := s.withTenant(ctx, tenantId, func(txCtx context.Context, _ gdb.TX) error {
		allowed, permissionErr := systemaccess.HasAnyAccessCode(
			txCtx,
			userId,
			[]string{"job-center:execution:list"},
		)
		if permissionErr != nil {
			return permissionErr
		}
		if !allowed {
			return permissionError("job.execution_view_forbidden")
		}
		_, accessErr := s.executionWithAccess(txCtx, executionId)
		return accessErr
	})
	if err != nil {
		return nil, nil, err
	}
	return s.subscribeExecutionLogs(tenantId, userId, executionId)
}
