package notification

import (
	"fmt"
	"sync"

	"vogo/internal/library/inputerror"
)

const (
	// 每个账号在本进程内最多保持的收件箱推送连接（多个标签页、窗口共用）。
	maxInboxStreamsPerUser = 5
	// 每个租户在本进程内最多保持的收件箱推送连接，一个租户占不满全进程的连接。
	maxInboxStreamsPerTenant = 200
	// 本进程收件箱推送连接总数上限：每条连接占一个 goroutine，每次心跳还要复核一次会话。
	maxInboxStreams = 1000
)

type noticeHub struct {
	mu           sync.RWMutex
	subscribers  map[string]map[chan struct{}]struct{}
	tenants      map[string]int
	total        int
	maxPerUser   int
	maxPerTenant int
	maxTotal     int
}

func newNoticeHub(maxPerUser, maxPerTenant, maxTotal int) *noticeHub {
	return &noticeHub{
		subscribers:  make(map[string]map[chan struct{}]struct{}),
		tenants:      make(map[string]int),
		maxPerUser:   maxPerUser,
		maxPerTenant: maxPerTenant,
		maxTotal:     maxTotal,
	}
}

func noticeHubKey(tenantId string, userId int64) string {
	return fmt.Sprintf("%s:%d", tenantId, userId)
}

// subscribe 登记一条推送连接；账号、租户或本进程的连接数到上限时直接拒绝。返回的取消函数可重复调用，只归还一次名额。
func (h *noticeHub) subscribe(tenantId string, userId int64) (<-chan struct{}, func(), error) {
	key := noticeHubKey(tenantId, userId)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subscribers[key]) >= h.maxPerUser {
		return nil, nil, inputerror.Invalid("notification.stream_user_limit")
	}
	if h.tenants[tenantId] >= h.maxPerTenant {
		return nil, nil, inputerror.Invalid("notification.stream_tenant_limit")
	}
	if h.total >= h.maxTotal {
		return nil, nil, inputerror.Invalid("notification.stream_global_limit")
	}
	channel := make(chan struct{}, 1)
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan struct{}]struct{})
	}
	h.subscribers[key][channel] = struct{}{}
	h.tenants[tenantId]++
	h.total++
	var once sync.Once
	return channel, func() { once.Do(func() { h.unsubscribe(tenantId, key, channel) }) }, nil
}

func (h *noticeHub) unsubscribe(tenantId, key string, channel chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subscribers[key], channel)
	if len(h.subscribers[key]) == 0 {
		delete(h.subscribers, key)
	}
	if h.tenants[tenantId] <= 1 {
		delete(h.tenants, tenantId)
	} else {
		h.tenants[tenantId]--
	}
	h.total--
}

func (h *noticeHub) publish(tenantId string, userIds []int64) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, userId := range userIds {
		for channel := range h.subscribers[noticeHubKey(tenantId, userId)] {
			select {
			case channel <- struct{}{}:
			default:
			}
		}
	}
}

var inboxNoticeHub = newNoticeHub(maxInboxStreamsPerUser, maxInboxStreamsPerTenant, maxInboxStreams)
