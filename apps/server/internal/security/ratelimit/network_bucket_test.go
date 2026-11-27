package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"vogo/internal/security/clientip"
)

// 拿到一个 /48 的攻击者能换出 65536 个 /64：同一 /48 内的 IP 桶合起来只能占公开凭据 clientip.NetworkBucketIPShares 个
// IP 桶的份额，被拒绝的请求不消耗凭据总额度；其他 /48 和 IPv4 来源不受影响（读取配置和长轮询都一样）。
func TestPublicCredentialShareIsCappedPerIPv6Slash48(t *testing.T) {
	for _, class := range []Class{ClassOpenAPI, ClassOpenStream} {
		counters := newLocalCounters()
		now := time.Unix(1_700_000_000, 0)
		const credential = "pub_00112233445566778899aabbccddeeff"
		limits, _ := LimitsFor(class, CredentialPublic)
		networkShare := limits.PerCredentialIP * clientip.NetworkBucketIPShares
		allowed := 0
		var last Decision
		for slash64 := range 2 * clientip.NetworkBucketIPShares {
			subject := Subject{ClientIP: fmt.Sprintf("2001:db8:1:%x::1", slash64), CredentialKind: CredentialPublic, Credential: credential}
			for range limits.PerCredentialIP {
				if last = counters.take(rulesFor(class, subject), now, Window); last.Allowed {
					allowed++
				}
			}
		}
		if allowed != networkShare || last.Dimension != DimensionCredentialNetwork {
			t.Fatalf("%s: one /48 got %d requests of the public credential (want %d), last decision %+v", class, allowed, networkShare, last)
		}
		credentialKey := ruleKey(t, rulesFor(class, Subject{ClientIP: "2001:db8:1::1", CredentialKind: CredentialPublic, Credential: credential}), DimensionCredential)
		if count := localCount(counters, credentialKey); count != networkShare {
			t.Fatalf("%s: rejected requests must not consume the credential total, count=%d want %d", class, count, networkShare)
		}
		for _, ip := range []string{"2001:db8:2:1::1", "203.0.113.9"} {
			subject := Subject{ClientIP: ip, CredentialKind: CredentialPublic, Credential: credential}
			for request := range limits.PerCredentialIP {
				if decision := counters.take(rulesFor(class, subject), now, Window); !decision.Allowed {
					t.Fatalf("%s: request %d from %s was rejected by the %s limit", class, request, ip, decision.Dimension)
				}
			}
			if decision := counters.take(rulesFor(class, subject), now, Window); decision.Allowed || decision.Dimension != DimensionCredentialIP {
				t.Fatalf("%s: %s must still be stopped by its own IP bucket share, got %+v", class, ip, decision)
			}
		}
	}
}

// ruleKey 返回指定维度的计数键。
func ruleKey(t *testing.T, rules []rule, dimension Dimension) string {
	t.Helper()
	for _, r := range rules {
		if r.dimension == dimension {
			return r.key
		}
	}
	t.Fatalf("no %s rule in %+v", dimension, rules)
	return ""
}

// 鉴权失败计数在 IP 桶之外再按 /48 计：同一 /48 内换 /64 继续制造鉴权失败，合计达到 InvalidOpenAPICredentialsPerNetwork 后，
// 整个 /48 在窗口结束前的开放接口请求都被拒绝；其他 /48 不受影响；IPv4 仍只按单个地址封禁。
func TestInvalidCredentialFailuresThrottleIPv6Slash48(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := limiterWith(&countingStore{err: errors.New("redis down")}, now)
	ctx := context.Background()
	for slash64 := range clientip.NetworkBucketIPShares {
		ip := fmt.Sprintf("2001:db8:1:%x::1", slash64)
		for range InvalidOpenAPICredentialsPerIP {
			limiter.RecordInvalidCredential(ctx, ip)
		}
	}
	token := func(ip string) Subject {
		return Subject{ClientIP: ip, CredentialKind: CredentialToken, Credential: "0123456789abcdef0123456789abcdef"}
	}
	for _, class := range []Class{ClassOpenAPI, ClassOpenStream} {
		decision := limiter.Allow(ctx, class, token("2001:db8:1:ff::1"))
		if decision.Allowed || decision.Dimension != DimensionInvalidCredentialNetwork || decision.RetryAfter <= 0 {
			t.Fatalf("%s: a fresh /64 of a /48 over the invalid credential limit must be rejected before the gate, got %+v", class, decision)
		}
	}
	if decision := limiter.Allow(ctx, ClassOpenAPI, token("2001:db8:2::1")); !decision.Allowed {
		t.Fatalf("another /48 must not be affected, got %+v", decision)
	}
	for range InvalidOpenAPICredentialsPerIP {
		limiter.RecordInvalidCredential(ctx, "203.0.113.1")
	}
	if decision := limiter.Allow(ctx, ClassOpenAPI, token("203.0.113.1")); decision.Allowed || decision.Dimension != DimensionInvalidCredential {
		t.Fatalf("an IPv4 address over the invalid credential limit must be rejected, got %+v", decision)
	}
	if decision := limiter.Allow(ctx, ClassOpenAPI, token("203.0.113.2")); !decision.Allowed {
		t.Fatalf("IPv4 addresses are still blocked one by one, got %+v", decision)
	}
}

// 带公开凭据的开放接口请求在 IP、凭据、凭据 + IP 桶、凭据 + 网络桶四个 scope 各建一个键，门禁拒绝后鉴权失败计数又在
// IP 桶和网络桶两个 scope 各建一个键。攻击者用随机凭据和随机 /48 同时刷满这六个 scope 时，后台账号等其他 scope 的新主体
// 仍然单独计数，不会被挤进溢出计数。
func TestLocalCountersReserveRoomWhenOpenAPIFloodsEveryScope(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := limiterWith(&countingStore{err: errors.New("redis down")}, now)
	ctx := context.Background()
	for i := range localMaxKeys / 2 {
		subject := Subject{ClientIP: fmt.Sprintf("2001:db8:%x::1", i), CredentialKind: CredentialPublic, Credential: fmt.Sprintf("pub_%032x", i)}
		limiter.Allow(ctx, ClassOpenAPI, subject)
		limiter.RecordInvalidCredential(ctx, subject.ClientIP)
	}
	flooded := []string{
		string(ClassOpenAPI) + "|" + string(DimensionIP),
		string(ClassOpenAPI) + "|" + string(DimensionCredential),
		string(ClassOpenAPI) + "|" + string(DimensionCredentialIP),
		string(ClassOpenAPI) + "|" + string(DimensionCredentialNetwork),
		invalidCredentialScope + "|" + string(DimensionInvalidCredential),
		invalidCredentialScope + "|" + string(DimensionInvalidCredentialNetwork),
	}
	for i := range limiter.local.shards {
		for _, scope := range flooded {
			if held := limiter.local.shards[i].scopeKeys[scope]; held < limiter.local.scopeMax {
				t.Fatalf("shard %d holds %d keys of %s, the flood must use up every scope's share", i, held, scope)
			}
		}
	}
	admin := rule{dimension: DimensionUser, key: "admin-user", scope: "admin.read|user", limit: 600}
	if decision := limiter.local.take([]rule{admin}, now, Window); !decision.Allowed || localCount(limiter.local, admin.key) != 1 {
		t.Fatalf("an open API flood must leave room for other scopes, got %+v count=%d", decision, localCount(limiter.local, admin.key))
	}
}
