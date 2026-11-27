package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// countingStore 记录调用次数并返回固定结果。
type countingStore struct {
	calls  int
	reply  []any
	err    error
	keys   int
	cancel context.CancelFunc
}

func (s *countingStore) Do(_ context.Context, _ string, args ...any) (*gvar.Var, error) {
	s.calls++
	if len(args) > 1 {
		s.keys, _ = args[1].(int)
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.err != nil {
		return nil, s.err
	}
	return gvar.New(s.reply), nil
}

func limiterWith(store Store, now time.Time) *Limiter {
	limiter := NewLimiter(func() (Store, error) { return store, nil })
	limiter.now = func() time.Time { return now }
	return limiter
}

// 后台请求按“租户 + 账号”和“租户”两级计数；开放接口先检查 IP 桶的鉴权失败次数，再按凭据和 IP 桶计数
// （publicKey 另按“凭据 + IP 桶”计数，Token 不按）；匿名入口只按 IP 桶。IPv6 来源另按网络桶（/48）检查鉴权失败次数，
// publicKey 另按“凭据 + 网络桶”计数；IPv4 的网络桶就是 IP 桶，不另外计数。
func TestRulesCoverTheExpectedDimensions(t *testing.T) {
	cases := []struct {
		class   Class
		subject Subject
		want    []Dimension
	}{
		{ClassAdminRead, Subject{TenantID: "t1", UserID: 7, ClientIP: "10.0.0.1"}, []Dimension{DimensionUser, DimensionTenant}},
		{ClassAdminCostlyRead, Subject{TenantID: "t1", UserID: 7}, []Dimension{DimensionUser, DimensionTenant}},
		{ClassAdminBulkRead, Subject{TenantID: "t1", UserID: 7}, []Dimension{DimensionUser, DimensionTenant}},
		{ClassAdminUpload, Subject{TenantID: "t1", UserID: 7}, []Dimension{DimensionUser, DimensionTenant}},
		{ClassAdminCostlyWrite, Subject{TenantID: "t1", UserID: 7}, []Dimension{DimensionUser, DimensionTenant}},
		{ClassOpenAPI, Subject{ClientIP: "10.0.0.1", CredentialKind: CredentialToken, Credential: "k"}, []Dimension{DimensionInvalidCredential, DimensionCredential, DimensionIP}},
		{ClassOpenAPI, Subject{ClientIP: "10.0.0.1", CredentialKind: CredentialPublic, Credential: "pub_x"}, []Dimension{DimensionInvalidCredential, DimensionCredentialIP, DimensionCredential, DimensionIP}},
		{ClassOpenStream, Subject{ClientIP: "10.0.0.1", CredentialKind: CredentialPublic, Credential: "pub_x"}, []Dimension{DimensionInvalidCredential, DimensionCredentialIP, DimensionCredential, DimensionIP}},
		{ClassOpenAPI, Subject{ClientIP: "10.0.0.1"}, []Dimension{DimensionInvalidCredential, DimensionIP}},
		{ClassOpenAPI, Subject{ClientIP: "2001:db8:1:2::1", CredentialKind: CredentialToken, Credential: "k"}, []Dimension{DimensionInvalidCredential, DimensionInvalidCredentialNetwork, DimensionCredential, DimensionIP}},
		{ClassOpenAPI, Subject{ClientIP: "2001:db8:1:2::1", CredentialKind: CredentialPublic, Credential: "pub_x"}, []Dimension{DimensionInvalidCredential, DimensionInvalidCredentialNetwork, DimensionCredentialIP, DimensionCredentialNetwork, DimensionCredential, DimensionIP}},
		{ClassOpenStream, Subject{ClientIP: "2001:db8:1:2::1", CredentialKind: CredentialPublic, Credential: "pub_x"}, []Dimension{DimensionInvalidCredential, DimensionInvalidCredentialNetwork, DimensionCredentialIP, DimensionCredentialNetwork, DimensionCredential, DimensionIP}},
		{ClassPortal, Subject{ClientIP: "2001:db8:1:2::1"}, []Dimension{DimensionIP}},
		{ClassPortal, Subject{ClientIP: "10.0.0.1"}, []Dimension{DimensionIP}},
		{ClassAdminAuth, Subject{ClientIP: "10.0.0.1"}, []Dimension{DimensionIP}},
		{ClassExempt, Subject{ClientIP: "10.0.0.1"}, nil},
	}
	for _, tc := range cases {
		rules := rulesFor(tc.class, tc.subject)
		if len(rules) != len(tc.want) {
			t.Fatalf("%s: got %d rules, want %v", tc.class, len(rules), tc.want)
		}
		for i, r := range rules {
			// 只有鉴权失败次数是只检查不计数的：它由门禁拒绝凭据时单独计数。
			invalidCredential := r.dimension == DimensionInvalidCredential || r.dimension == DimensionInvalidCredentialNetwork
			if r.dimension != tc.want[i] || r.limit <= 0 || r.checkOnly != invalidCredential {
				t.Fatalf("%s: rule %d = %+v, want dimension %s", tc.class, i, r, tc.want[i])
			}
		}
	}
}

// IPv6 同一 /64 内换地址计入同一个桶；键里只保存哈希，不出现原始 IP、租户或凭据。
func TestRuleKeysBucketIPv6AndHideIdentifiers(t *testing.T) {
	a := rulesFor(ClassPortal, Subject{ClientIP: "2001:db8:1:2::1"})
	b := rulesFor(ClassPortal, Subject{ClientIP: "2001:db8:1:2:ffff::9"})
	c := rulesFor(ClassPortal, Subject{ClientIP: "2001:db8:1:3::1"})
	if a[0].key != b[0].key || a[0].key == c[0].key {
		t.Fatal("IPv6 addresses must be counted per /64")
	}
	rules := rulesFor(ClassOpenAPI, Subject{ClientIP: "203.0.113.9", CredentialKind: CredentialToken, Credential: "secretkeyid"})
	for _, r := range rules {
		if len(r.key) != len(keyPrefix)+64 {
			t.Fatalf("rate limit keys must be hashed, got %s", r.key)
		}
	}
}

// 本进程计数与 Redis 脚本语义一致：任一级到达上限即拒绝，被拒绝的请求不消耗其他级的额度；窗口过后重新计数。
func TestLocalCountersRejectWithoutConsumingOtherDimensions(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	user := rule{dimension: DimensionUser, key: "user", limit: 2}
	tenant := rule{dimension: DimensionTenant, key: "tenant", limit: 3}
	for i := 0; i < 2; i++ {
		if decision := counters.take([]rule{user, tenant}, now, Window); !decision.Allowed {
			t.Fatalf("request %d within the limit must pass", i)
		}
	}
	for i := 0; i < 5; i++ {
		if decision := counters.take([]rule{user, tenant}, now, Window); decision.Allowed || decision.Dimension != DimensionUser || decision.RetryAfter != Window {
			t.Fatalf("a request over the account limit must be rejected by the account counter, got %+v", decision)
		}
	}
	other := rule{dimension: DimensionUser, key: "other-user", limit: 2}
	if decision := counters.take([]rule{other, tenant}, now, Window); !decision.Allowed {
		t.Fatal("rejected requests must not consume the tenant's remaining quota")
	}
	if decision := counters.take([]rule{other, tenant}, now, Window); decision.Allowed || decision.Dimension != DimensionTenant {
		t.Fatalf("the tenant counter must stop the tenant at its limit, got %+v", decision)
	}
	if decision := counters.take([]rule{user, tenant}, now.Add(Window), Window); !decision.Allowed {
		t.Fatal("a new window must start a new count")
	}
}

// fillScopes 是占满本进程计数用的 scope 数：每个 scope 只能占每个分片的 1/localScopeShareDivisor。
const fillScopes = localScopeShareDivisor

// fillScope 是第 i 个填充键所在的 scope。
func fillScope(i int) string {
	return fmt.Sprintf("fill|%d", i%fillScopes)
}

// fillLocalCounters 用 n 个互不相同、窗口内仍有效的键（轮流落在 fillScopes 个 scope）占满本进程计数。
func fillLocalCounters(counters *localCounters, n int, now time.Time) {
	for i := range n {
		counters.take([]rule{{dimension: DimensionIP, key: fmt.Sprintf("fill-%d", i), scope: fillScope(i), limit: 2}}, now, Window)
	}
}

// localCount 返回键在所属分片里的计数。
func localCount(counters *localCounters, key string) int {
	shard := &counters.shards[shardIndex(key)]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	return shard.windows[key].count
}

// 本进程计数满载（窗口内的键都没过期）时，新主体仍然受限：同一类别维度的新主体共用一个溢出计数，阈值是单个主体的
// localOverflowLimitFactor 倍；其他类别维度的新主体有各自的溢出计数，已在表里的主体照常单独计数。
func TestLocalCountersKeepCountingNewKeysWhenFull(t *testing.T) {
	counters := newLocalCounters()
	counters.setShardMax(1)
	now := time.Unix(1_700_000_000, 0)
	fillLocalCounters(counters, 50*localShardCount, now)
	for i := range counters.shards {
		if len(counters.shards[i].windows) != 1 {
			t.Fatalf("shard %d holds %d keys, the fill must reach every shard", i, len(counters.shards[i].windows))
		}
	}
	fresh := rule{dimension: DimensionIP, key: "fresh-subject", scope: "portal|ip", limit: 1}
	for i := range localOverflowLimitFactor {
		if decision := counters.take([]rule{fresh}, now, Window); !decision.Allowed {
			t.Fatalf("request %d of new subjects within the shared overflow allowance must pass, got %+v", i, decision)
		}
	}
	if decision := counters.take([]rule{fresh}, now, Window); decision.Allowed || decision.Dimension != DimensionIP {
		t.Fatalf("new subjects must still be limited while the local counters are full, got %+v", decision)
	}
	another := rule{dimension: DimensionIP, key: "another-subject", scope: "portal|ip", limit: 1}
	if decision := counters.take([]rule{another}, now, Window); decision.Allowed {
		t.Fatal("new subjects of the same class and dimension must share one overflow counter")
	}
	callback := rule{dimension: DimensionIP, key: "callback-subject", scope: "callback|ip", limit: 1}
	if decision := counters.take([]rule{callback}, now, Window); !decision.Allowed {
		t.Fatal("another class must not be blocked by the overflow of a flooded class")
	}
	tracked := rule{dimension: DimensionIP, key: "fill-0", scope: fillScope(0), limit: 2}
	if decision := counters.take([]rule{tracked}, now, Window); !decision.Allowed || localCount(counters, tracked.key) != 2 {
		t.Fatalf("a subject already in the table keeps its own counter, got %+v count=%d", decision, localCount(counters, tracked.key))
	}
	if decision := counters.take([]rule{fresh}, now.Add(Window+localPruneInterval), Window); !decision.Allowed {
		t.Fatal("expired windows must be pruned so new subjects get their own counter again")
	}
}

// 一个 scope 被刷满时只占它自己的份额：匿名流量用大量 IP 桶占满开放接口的计数，后台账号等其他 scope 的新主体
// 仍然单独计数，不会被挤进溢出计数。
func TestLocalCountersReserveRoomForOtherScopes(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	for i := range 2 * localMaxKeys {
		counters.take([]rule{{dimension: DimensionIP, key: fmt.Sprintf("flood-%d", i), scope: "open.api|ip", limit: 600}}, now, Window)
	}
	for i := range counters.shards {
		if counters.shards[i].scopeKeys["open.api|ip"] < counters.scopeMax {
			t.Fatalf("shard %d holds %d flood keys, the flood must use up the scope's share everywhere", i, counters.shards[i].scopeKeys["open.api|ip"])
		}
	}
	admin := rule{dimension: DimensionUser, key: "admin-user", scope: "admin.read|user", limit: 600}
	if decision := counters.take([]rule{admin}, now, Window); !decision.Allowed || localCount(counters, admin.key) != 1 {
		t.Fatalf("a flooded scope must leave room for other scopes, got %+v count=%d", decision, localCount(counters, admin.key))
	}
}

// 鉴权失败计数只检查不计数。份额用完后若按共用的溢出计数拒绝，攻击者在新 IP 上制造几十次鉴权失败，
// 就能让之后所有新来源的开放接口请求一律 429。溢出位置上的只检查规则必须放行。
func TestLocalCountersDoNotRejectNewSubjectsOnASharedCheckOnlyOverflow(t *testing.T) {
	counters := newLocalCounters()
	counters.setShardMax(1)
	now := time.Unix(1_700_000_000, 0)
	fillLocalCounters(counters, 50*localShardCount, now)
	// IPv4 只有 IP 桶一级，IPv6 另有网络桶一级：两级的共用溢出计数都被刷满。
	for i := range InvalidOpenAPICredentialsPerNetwork * localOverflowLimitFactor * 2 {
		counters.take(invalidCredentialRules(fmt.Sprintf("203.0.113.%d", i%250), false), now, Window)
		counters.take(invalidCredentialRules(fmt.Sprintf("2001:db8:%x::1", i%250), false), now, Window)
	}
	for _, ip := range []string{"198.51.100.7", "2001:db8:ffff::1"} {
		if decision := counters.take(invalidCredentialRules(ip, true), now, Window); !decision.Allowed {
			t.Fatalf("%s: a check-only rule on a shared overflow counter must not reject new subjects, got %+v", ip, decision)
		}
	}
}

// 满载时清理按时间间隔触发：间隔内的请求不扫描任何键，间隔到了每个分片最多扫描一次，单次请求的开销不随键数线性增长。
func TestLocalCountersPruneByIntervalNotPerRequest(t *testing.T) {
	counters := newLocalCounters()
	start := time.Unix(1_700_000_000, 0)
	fillLocalCounters(counters, localMaxKeys, start)
	const requests = 10_000
	takeFresh := func(round string, now time.Time) int64 {
		before := counters.pruneVisits.Load()
		for i := range requests {
			counters.take([]rule{{dimension: DimensionIP, key: fmt.Sprintf("%s-%d", round, i), scope: "portal|ip", limit: 10}}, now, Window)
		}
		return counters.pruneVisits.Load() - before
	}
	if visits := takeFresh("within", start.Add(localPruneInterval/2)); visits != 0 {
		t.Fatalf("requests inside the prune interval must not scan the table, scanned %d windows", visits)
	}
	if visits := takeFresh("after", start.Add(localPruneInterval)); visits > localMaxKeys+localShardCount {
		t.Fatalf("each shard must be pruned at most once per interval: %d requests scanned %d windows (table holds %d)", requests, visits, localMaxKeys)
	}
}

// 分片后一次请求的几级计数可能落在不同分片，并发时仍然先检查全部再一起加一：放行总数恰好等于租户上限。
func TestLocalCountersStayExactUnderConcurrency(t *testing.T) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	tenant := rule{dimension: DimensionTenant, key: "tenant-shared", scope: "admin.read|tenant", limit: 100}
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			user := rule{dimension: DimensionUser, key: fmt.Sprintf("user-%d", worker), scope: "admin.read|user", limit: 1000}
			for range 50 {
				if counters.take([]rule{user, tenant}, now, Window).Allowed {
					allowed.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != int64(tenant.limit) || localCount(counters, tenant.key) != tenant.limit {
		t.Fatalf("allowed %d requests, tenant count %d, want exactly %d", allowed.Load(), localCount(counters, tenant.key), tenant.limit)
	}
}

// 满载后的单次计数不能随键数线性变慢（修复前每次都在全局锁内扫描整张表）。
func BenchmarkLocalCountersTakeWhenFull(b *testing.B) {
	counters := newLocalCounters()
	now := time.Unix(1_700_000_000, 0)
	fillLocalCounters(counters, localMaxKeys, now)
	b.ResetTimer()
	for i := range b.N {
		counters.take([]rule{{dimension: DimensionIP, key: fmt.Sprintf("bench-%d", i), scope: "portal|ip", limit: 10}}, now, Window)
	}
}

// Redis 出错时退回本进程计数，并在熔断期内不再访问 Redis；熔断结束后重新使用 Redis。
func TestLimiterFallsBackToLocalCountersWhenRedisFails(t *testing.T) {
	store := &countingStore{err: errors.New("redis down")}
	now := time.Unix(1_700_000_000, 0)
	limiter := limiterWith(store, now)
	subject := Subject{ClientIP: "198.51.100.7"}
	limits, _ := LimitsFor(ClassAdminAuth, CredentialNone)
	for i := 0; i < limits.PerIP; i++ {
		if decision := limiter.Allow(context.Background(), ClassAdminAuth, subject); !decision.Allowed {
			t.Fatalf("request %d within the limit must pass during a Redis outage", i)
		}
	}
	if decision := limiter.Allow(context.Background(), ClassAdminAuth, subject); decision.Allowed {
		t.Fatal("the local counters must keep enforcing the limit during a Redis outage")
	}
	if store.calls != 1 {
		t.Fatalf("Redis must not be retried inside the breaker window, got %d calls", store.calls)
	}
	store.err = nil
	store.reply = []any{0, 0}
	limiter.now = func() time.Time { return now.Add(redisRetryDelay) }
	if decision := limiter.Allow(context.Background(), ClassAdminAuth, subject); !decision.Allowed || store.calls != 2 {
		t.Fatalf("Redis must be used again after the breaker window, decision=%+v calls=%d", decision, store.calls)
	}
}

// 请求已取消导致的 Redis 错误不算 Redis 故障。
func TestLimiterIgnoresErrorsFromCanceledRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	store := &countingStore{err: context.Canceled, cancel: cancel}
	limiter := limiterWith(store, time.Unix(1_700_000_000, 0))
	if decision := limiter.Allow(ctx, ClassPortal, Subject{ClientIP: "198.51.100.8"}); !decision.Allowed {
		t.Fatal("a canceled request must not be rejected")
	}
	if limiter.redisRetryAt.Load() != 0 {
		t.Fatal("a canceled request must not open the Redis breaker")
	}
}

// Redis 返回拒绝时带回被拒绝的维度和剩余时间。
func TestLimiterReportsTheRejectingDimension(t *testing.T) {
	store := &countingStore{reply: []any{2, 1500}}
	limiter := limiterWith(store, time.Unix(1_700_000_000, 0))
	decision := limiter.Allow(context.Background(), ClassAdminWrite, Subject{TenantID: "t1", UserID: 9})
	if decision.Allowed || decision.Dimension != DimensionTenant || decision.RetryAfter != 1500*time.Millisecond || store.keys != 2 {
		t.Fatalf("unexpected decision %+v keys=%d", decision, store.keys)
	}
}

// 真实 Redis 上的计数脚本：账号到达上限后被拒绝，被拒绝的请求不消耗租户额度，拒绝时返回剩余时间。
func TestWindowScriptOnRedis(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	tenant := fmt.Sprintf("r7c_ratelimit_%d", utility.GenID())
	limiter := NewLimiter(defaultRedis)
	alice := Subject{TenantID: tenant, UserID: 1}
	bob := Subject{TenantID: tenant, UserID: 2}
	var keys []string
	for _, subject := range []Subject{alice, bob} {
		for _, r := range rulesFor(ClassAdminCostlyWrite, subject) {
			keys = append(keys, r.key)
		}
	}
	t.Cleanup(func() { _, _ = g.Redis().Del(context.Background(), keys...) })

	limits, _ := LimitsFor(ClassAdminCostlyWrite, CredentialNone)
	for i := 0; i < limits.PerUser; i++ {
		if decision := limiter.Allow(ctx, ClassAdminCostlyWrite, alice); !decision.Allowed {
			t.Fatalf("request %d within the account limit must pass", i)
		}
	}
	for i := 0; i < 3; i++ {
		decision := limiter.Allow(ctx, ClassAdminCostlyWrite, alice)
		if decision.Allowed || decision.Dimension != DimensionUser || decision.RetryAfter <= 0 || decision.RetryAfter > Window {
			t.Fatalf("requests over the account limit must be rejected with a retry delay, got %+v", decision)
		}
	}
	tenantKey := rulesFor(ClassAdminCostlyWrite, alice)[1].key
	count, err := g.Redis().Get(ctx, tenantKey)
	if err != nil || count.Int() != limits.PerUser {
		t.Fatalf("rejected requests must not consume the tenant quota, tenant count=%v err=%v", count, err)
	}
	if decision := limiter.Allow(ctx, ClassAdminCostlyWrite, bob); !decision.Allowed {
		t.Fatal("another account in the same tenant must still pass")
	}
}

// 开放接口的鉴权失败按 IP 桶累计：正常请求不计入；达到上限后同一 IP 桶的开放接口请求（含长轮询）直接拒绝，
// 被拒绝的请求不消耗凭据额度；其他 IP 桶和非开放接口不受影响；窗口结束后恢复。
func TestInvalidCredentialFailuresThrottleOpenAPIByIP(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := limiterWith(&countingStore{err: errors.New("redis down")}, now)
	ctx := context.Background()
	attacker := Subject{ClientIP: "198.51.100.20", CredentialKind: CredentialToken, Credential: "0123456789abcdef0123456789abcdef"}
	for i := 0; i < 2*InvalidOpenAPICredentialsPerIP; i++ {
		if decision := limiter.Allow(ctx, ClassOpenAPI, attacker); !decision.Allowed {
			t.Fatalf("request %d: successful calls must not count as invalid credentials, got %+v", i, decision)
		}
	}
	for range InvalidOpenAPICredentialsPerIP {
		limiter.RecordInvalidCredential(ctx, attacker.ClientIP)
	}
	credentialKey := rulesFor(ClassOpenAPI, attacker)[1].key
	before := localCount(limiter.local, credentialKey)
	for _, class := range []Class{ClassOpenAPI, ClassOpenStream} {
		decision := limiter.Allow(ctx, class, attacker)
		if decision.Allowed || decision.Dimension != DimensionInvalidCredential || decision.RetryAfter <= 0 {
			t.Fatalf("%s: an IP over the invalid credential limit must be rejected before the gate, got %+v", class, decision)
		}
	}
	if after := localCount(limiter.local, credentialKey); after != before {
		t.Fatalf("rejected requests must not consume the credential quota, count %d -> %d", before, after)
	}
	if decision := limiter.Allow(ctx, ClassOpenAPI, Subject{ClientIP: "198.51.100.21"}); !decision.Allowed {
		t.Fatal("another IP bucket must not be affected")
	}
	if decision := limiter.Allow(ctx, ClassPortal, Subject{ClientIP: attacker.ClientIP}); !decision.Allowed {
		t.Fatal("first-party portal routes are not gated by open API credentials")
	}
	limiter.now = func() time.Time { return now.Add(Window) }
	if decision := limiter.Allow(ctx, ClassOpenAPI, attacker); !decision.Allowed {
		t.Fatal("a new window must lift the invalid credential block")
	}
}

// 真实 Redis 上的鉴权失败计数：开放接口请求只检查不计数，门禁记录的失败达到上限后同一 IP 桶的请求被拒绝。
func TestInvalidCredentialCountOnRedis(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	limiter := NewLimiter(defaultRedis)
	ip := fmt.Sprintf("2001:db8:%x:%x::1", utility.GenID()&0xffff, utility.GenID()&0xffff)
	subject := Subject{ClientIP: ip, CredentialKind: CredentialToken, Credential: fmt.Sprintf("%032d", utility.GenID())}
	rules := rulesFor(ClassOpenAPI, subject)
	keys := make([]string, 0, len(rules))
	for _, r := range rules {
		keys = append(keys, r.key)
	}
	t.Cleanup(func() { _, _ = g.Redis().Del(context.Background(), keys...) })

	for i := 0; i < 3; i++ {
		if decision := limiter.Allow(ctx, ClassOpenAPI, subject); !decision.Allowed {
			t.Fatalf("request %d must pass before any invalid credential", i)
		}
	}
	for _, dimension := range []Dimension{DimensionInvalidCredential, DimensionInvalidCredentialNetwork} {
		if count, err := g.Redis().Get(ctx, ruleKey(t, rules, dimension)); err != nil || !count.IsNil() {
			t.Fatalf("open API requests must only check the %s count, got %v err=%v", dimension, count, err)
		}
	}
	for range InvalidOpenAPICredentialsPerIP {
		limiter.RecordInvalidCredential(ctx, ip)
	}
	decision := limiter.Allow(ctx, ClassOpenAPI, subject)
	if decision.Allowed || decision.Dimension != DimensionInvalidCredential || decision.RetryAfter <= 0 || decision.RetryAfter > Window {
		t.Fatalf("the IP bucket must be rejected after %d invalid credentials, got %+v", InvalidOpenAPICredentialsPerIP, decision)
	}
	count, err := g.Redis().Get(ctx, ruleKey(t, rules, DimensionCredential))
	if err != nil || count.Int() != 3 {
		t.Fatalf("rejected requests must not consume the credential quota, count=%v err=%v", count, err)
	}
}
