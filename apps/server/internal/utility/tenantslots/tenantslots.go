// Package tenantslots 限制进程内同时进行的重任务：全站总数和每个租户的数量，可选每个账号同时只占一个。
// 名额用完时直接返回错误，不让请求排队占着连接；调用方按错误类型给出各自的提示。
package tenantslots

import (
	"errors"
	"sync"
)

var (
	// ErrOwnerBusy 同一账号已经占着一个名额。
	ErrOwnerBusy = errors.New("tenantslots: owner already holds a slot")
	// ErrTenantBusy 本租户的名额已用完。
	ErrTenantBusy = errors.New("tenantslots: tenant limit reached")
	// ErrGlobalBusy 全站的名额已用完。
	ErrGlobalBusy = errors.New("tenantslots: global limit reached")
)

// Limiter 记录正在进行的任务数；零值不可用，用 New 创建。
type Limiter struct {
	mu           sync.Mutex
	maxTotal     int
	maxPerTenant int
	total        int
	tenants      map[string]int
	owners       map[string]struct{}
}

// New 创建全站最多 maxTotal 个、每个租户最多 maxPerTenant 个名额的限制器。
func New(maxTotal, maxPerTenant int) *Limiter {
	return &Limiter{
		maxTotal:     maxTotal,
		maxPerTenant: maxPerTenant,
		tenants:      make(map[string]int),
		owners:       make(map[string]struct{}),
	}
}

// Acquire 为租户占用一个名额；owner 不为空时同一 owner 同时只能占一个。依次检查账号、租户、全站，
// 返回对应的错误。返回的 release 可以重复调用，只归还一次名额。
func (l *Limiter) Acquire(tenant, owner string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if owner != "" {
		if _, busy := l.owners[owner]; busy {
			return nil, ErrOwnerBusy
		}
	}
	if l.tenants[tenant] >= l.maxPerTenant {
		return nil, ErrTenantBusy
	}
	if l.total >= l.maxTotal {
		return nil, ErrGlobalBusy
	}
	l.total++
	l.tenants[tenant]++
	if owner != "" {
		l.owners[owner] = struct{}{}
	}
	var once sync.Once
	return func() { once.Do(func() { l.release(tenant, owner) }) }, nil
}

func (l *Limiter) release(tenant, owner string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if l.tenants[tenant] <= 1 {
		delete(l.tenants, tenant)
	} else {
		l.tenants[tenant]--
	}
	if owner != "" {
		delete(l.owners, owner)
	}
}
