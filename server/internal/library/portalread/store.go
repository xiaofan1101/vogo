package portalread

import (
	"container/list"
	"sync"
	"time"
)

type entry struct {
	key      string
	value    any
	size     int
	tenantID string
	version  string
	expires  time.Time
}

// store 是按内存大小限制的缓存，满了先丢最久没用的。
type store struct {
	mu    sync.Mutex
	limit int
	bytes int
	items map[string]*list.Element
	order *list.List // 最近用过的在前
}

func newStore(limit int) *store {
	return &store{limit: limit, items: map[string]*list.Element{}, order: list.New()}
}

func (s *store) get(key string) (entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	element, ok := s.items[key]
	if !ok {
		return entry{}, false
	}
	s.order.MoveToFront(element)
	return element.Value.(entry), true
}

func (s *store) put(key string, value entry) {
	if value.size > s.limit {
		return
	}
	value.key = key
	s.mu.Lock()
	defer s.mu.Unlock()
	if element, ok := s.items[key]; ok {
		s.remove(element)
	}
	for s.bytes+value.size > s.limit {
		s.remove(s.order.Back())
	}
	s.items[key] = s.order.PushFront(value)
	s.bytes += value.size
}

func (s *store) remove(element *list.Element) {
	removed := s.order.Remove(element).(entry)
	delete(s.items, removed.key)
	s.bytes -= removed.size
}
