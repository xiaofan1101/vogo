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

// 带公开凭据的开放接口请求在 IP、凭据、凭据 + IP 桶、凭据 + 网络桶四个 scope 各建一个键。攻击者用随机凭据和随机 /48
// 同时刷满这四个 scope 时，后台账号等其他 scope 的新主体仍然单独计数，不会被挤进溢出计数。
func TestLocalCountersReserveRoomWhenOpenAPIFloodsEveryScope(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := limiterWith(&countingStore{err: errors.New("redis down")}, now)
	ctx := context.Background()
	for i := range localMaxKeys / 2 {
		subject := Subject{ClientIP: fmt.Sprintf("2001:db8:%x::1", i), CredentialKind: CredentialPublic, Credential: fmt.Sprintf("pub_%032x", i)}
		limiter.Allow(ctx, ClassOpenAPI, subject)
	}
	flooded := []string{
		string(ClassOpenAPI) + "|" + string(DimensionIP),
		string(ClassOpenAPI) + "|" + string(DimensionCredential),
		string(ClassOpenAPI) + "|" + string(DimensionCredentialIP),
		string(ClassOpenAPI) + "|" + string(DimensionCredentialNetwork),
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
