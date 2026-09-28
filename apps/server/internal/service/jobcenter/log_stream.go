package jobcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	systemservice "vogo/internal/service/system"
)

type executionLogSubscriptionKey struct {
	tenantId    string
	executionId int64
}

func (s *Service) subscribeExecutionLogs(tenantId string, executionId int64) (<-chan struct{}, func()) {
	key := executionLogSubscriptionKey{tenantId: tenantId, executionId: executionId}
	events := make(chan struct{}, 1)
	s.logSubscribersMu.Lock()
	if s.logSubscribers == nil {
		s.logSubscribers = make(map[executionLogSubscriptionKey]map[chan struct{}]struct{})
	}
	if s.logSubscribers[key] == nil {
		s.logSubscribers[key] = make(map[chan struct{}]struct{})
	}
	s.logSubscribers[key][events] = struct{}{}
	s.logSubscribersMu.Unlock()

	return events, func() {
		s.logSubscribersMu.Lock()
		defer s.logSubscribersMu.Unlock()
		delete(s.logSubscribers[key], events)
		if len(s.logSubscribers[key]) == 0 {
			delete(s.logSubscribers, key)
		}
	}
}

func (s *Service) notifyExecutionLogs(tenantId string, executionId int64) {
	key := executionLogSubscriptionKey{tenantId: tenantId, executionId: executionId}
	s.logSubscribersMu.Lock()
	defer s.logSubscribersMu.Unlock()
	for events := range s.logSubscribers[key] {
		select {
		case events <- struct{}{}:
		default:
		}
	}
}

// SubscribeExecutionLogs authorizes the current administrator before opening a
// long-lived stream. The stream itself holds no database transaction.
func (s *Service) SubscribeExecutionLogs(ctx context.Context, executionId int64) (<-chan struct{}, func(), error) {
	if executionId <= 0 {
		return nil, nil, inputError("执行记录 ID 不能为空")
	}
	tenantId := tenantIdFromContext(ctx)
	err := s.withTenant(ctx, tenantId, func(txCtx context.Context, _ gdb.TX) error {
		allowed, permissionErr := systemservice.Menu().HasAnyAccessCode(
			txCtx,
			userIdFromContext(txCtx),
			[]string{"job-center:execution:list"},
		)
		if permissionErr != nil {
			return permissionErr
		}
		if !allowed {
			return permissionError("无执行记录查看权限")
		}
		_, accessErr := s.executionWithAccess(txCtx, executionId)
		return accessErr
	})
	if err != nil {
		return nil, nil, err
	}
	events, unsubscribe := s.subscribeExecutionLogs(tenantId, executionId)
	return events, unsubscribe, nil
}
