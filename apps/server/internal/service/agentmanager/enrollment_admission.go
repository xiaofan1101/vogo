package agentmanager

import (
	"net"
	"strings"
	"sync"
	"time"
)

type sourceRateWindow struct {
	started time.Time
	count   int
}

const maxRateLimitedSources = 4096

// sourceRateLimiter 按来源计数，每个来源在一个窗口内最多放行 limit 次。
type sourceRateLimiter struct {
	mu        sync.Mutex
	window    time.Duration
	sources   map[string]sourceRateWindow
	lastPrune time.Time
}

func newSourceRateLimiter(window time.Duration) *sourceRateLimiter {
	return &sourceRateLimiter{window: window, sources: make(map[string]sourceRateWindow)}
}

// Allow 按调用时传入的 limit 判断：后台调整上限后不用重启，已在窗口里的来源按新上限继续计数。
func (l *sourceRateLimiter) Allow(source string, limit int, now time.Time) bool {
	if l == nil || limit <= 0 || l.window <= 0 {
		return false
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "unknown"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	current, exists := l.sources[source]
	if !exists || !now.Before(current.started.Add(l.window)) {
		if !exists && len(l.sources) >= maxRateLimitedSources {
			return false
		}
		l.sources[source] = sourceRateWindow{started: now, count: 1}
		return true
	}
	if current.count >= limit {
		return false
	}
	current.count++
	l.sources[source] = current
	return true
}

func (l *sourceRateLimiter) prune(now time.Time) {
	if !l.lastPrune.IsZero() && now.Before(l.lastPrune.Add(l.window)) {
		return
	}
	l.lastPrune = now
	for source, current := range l.sources {
		if !now.Before(current.started.Add(l.window)) {
			delete(l.sources, source)
		}
	}
}

// rateLimitSource 返回来源限流使用的键：IPv4 按单个地址；IPv6 按 /64 网段，一个用户通常分到整个 /64，
// 按单个地址计数既限不住，也会让对方用不同地址占满来源表。
func rateLimitSource(sourceIP string) string {
	ip := net.ParseIP(sourceIP)
	if ip == nil || ip.To4() != nil {
		return sourceIP
	}
	return (&net.IPNet{IP: ip.Mask(net.CIDRMask(64, 128)), Mask: net.CIDRMask(64, 128)}).String()
}

func enrollmentSourceIP(remoteAddress string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddress))
	if err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(remoteAddress)); ip != nil {
		return ip.String()
	}
	return "unknown"
}

func buildPendingEnrollmentCountSQL() string {
	return "SELECT id FROM agent_node WHERE tenant_id=$1 AND status='pending' AND deleted_at IS NULL LIMIT $2"
}

func buildEnrollmentAdmissionLockKey(tenantID string) string {
	return "vogo:agent-enrollment:" + strings.TrimSpace(tenantID)
}
