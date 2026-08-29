package agentmanager

import (
	"net"
	"strings"
	"sync"
	"time"
)

type enrollmentRateWindow struct {
	started time.Time
	count   int
}

const maxEnrollmentRateSources = 4096

type enrollmentRateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	sources   map[string]enrollmentRateWindow
	lastPrune time.Time
}

func newEnrollmentRateLimiter(limit int, window time.Duration) *enrollmentRateLimiter {
	return &enrollmentRateLimiter{limit: limit, window: window, sources: make(map[string]enrollmentRateWindow)}
}

func (l *enrollmentRateLimiter) Allow(source string, now time.Time) bool {
	if l == nil || l.limit <= 0 || l.window <= 0 {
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
		if !exists && len(l.sources) >= maxEnrollmentRateSources {
			return false
		}
		l.sources[source] = enrollmentRateWindow{started: now, count: 1}
		return true
	}
	if current.count >= l.limit {
		return false
	}
	current.count++
	l.sources[source] = current
	return true
}

func (l *enrollmentRateLimiter) prune(now time.Time) {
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
