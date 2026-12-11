package agentmanager

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"vogo/internal/library/ratelimit"
)

// 网关准入的限流计数保存在 Redis，多个 Server 节点共享同一份额度（Redis 不可用时各节点退回本进程计数）。
const (
	handshakeRateScope        = "agent-manager:handshake"
	enrollmentRateScope       = "agent-manager:enrollment"
	diagnosticReportScope     = "agent-manager:diagnostic-report"
	configurationResolveScope = "agent-manager:configuration-resolve"
)

// allowSourceRate 按来源计数：每个来源每分钟最多放行 perMinute 次，上限每次调用时传入，后台调整后不用重启。
func allowSourceRate(ctx context.Context, scope, sourceIP string, perMinute int) bool {
	source := rateLimitSource(strings.TrimSpace(sourceIP))
	if source == "" {
		source = "unknown"
	}
	return ratelimit.Default().AllowKey(ctx, scope, source, perMinute, time.Minute).Allowed
}

// allowNodeInterval 要求同一个 Agent 节点两次被受理至少相隔 gap，被拒绝的请求不重新计时。
func allowNodeInterval(ctx context.Context, scope string, nodeID int64, gap time.Duration) bool {
	return ratelimit.Default().AllowKey(ctx, scope, strconv.FormatInt(nodeID, 10), 1, gap).Allowed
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
