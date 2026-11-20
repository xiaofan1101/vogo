package notification

import (
	"fmt"
	"sync"

	"vogo/internal/inputerror"
)

const (
	// 每个账号在本进程内最多保持的收件箱推送连接（多个标签页、窗口共用）。
	maxInboxStreamsPerUser = 5
	// 本进程收件箱推送连接总数上限：每条连接占一个 goroutine，每次心跳还要复核一次会话。
	maxInboxStreams = 1000
)

type noticeHub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan struct{}]struct{}
	total       int
	maxPerUser  int
	maxTotal    int
}

func newNoticeHub(maxPerUser, maxTotal int) *noticeHub {
	return &noticeHub{subscribers: make(map[string]map[chan struct{}]struct{}), maxPerUser: maxPerUser, maxTotal: maxTotal}
}

func noticeHubKey(tenantId string, userId int64) string {
	return fmt.Sprintf("%s:%d", tenantId, userId)
}

// subscribe 登记一条推送连接；账号或本进程的连接数到上限时直接拒绝。返回的取消函数可重复调用，只归还一次名额。
func (h *noticeHub) subscribe(tenantId string, userId int64) (<-chan struct{}, func(), error) {
	key := noticeHubKey(tenantId, userId)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subscribers[key]) >= h.maxPerUser {
		return nil, nil, inputerror.Invalid("收件箱推送连接过多，请关闭多余的页面后重试")
	}
	if h.total >= h.maxTotal {
		return nil, nil, inputerror.Invalid("当前推送连接较多，请稍后重试")
	}
	channel := make(chan struct{}, 1)
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan struct{}]struct{})
	}
	h.subscribers[key][channel] = struct{}{}
	h.total++
	var once sync.Once
	return channel, func() { once.Do(func() { h.unsubscribe(key, channel) }) }, nil
}

func (h *noticeHub) unsubscribe(key string, channel chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subscribers[key], channel)
	h.total--
	if len(h.subscribers[key]) == 0 {
		delete(h.subscribers, key)
	}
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

var inboxNoticeHub = newNoticeHub(maxInboxStreamsPerUser, maxInboxStreams)
