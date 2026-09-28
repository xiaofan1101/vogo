package notification

import (
	"fmt"
	"sync"
)

type noticeHub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan struct{}]struct{}
}

func newNoticeHub() *noticeHub {
	return &noticeHub{subscribers: make(map[string]map[chan struct{}]struct{})}
}

func noticeHubKey(tenantId string, userId int64) string {
	return fmt.Sprintf("%s:%d", tenantId, userId)
}

func (h *noticeHub) subscribe(tenantId string, userId int64) (<-chan struct{}, func()) {
	key := noticeHubKey(tenantId, userId)
	channel := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan struct{}]struct{})
	}
	h.subscribers[key][channel] = struct{}{}
	h.mu.Unlock()
	return channel, func() {
		h.mu.Lock()
		delete(h.subscribers[key], channel)
		if len(h.subscribers[key]) == 0 {
			delete(h.subscribers, key)
		}
		h.mu.Unlock()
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

var inboxNoticeHub = newNoticeHub()
