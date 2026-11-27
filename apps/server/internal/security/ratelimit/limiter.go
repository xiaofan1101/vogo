package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/security/clientip"
	"vogo/internal/security/safelog"
)

// Redis 不可用时的策略：退回本进程内的固定窗口计数，并在 redisRetryDelay 内不再访问 Redis。
//   - 不放行：后台鉴权本身依赖 Redis，Redis 故障时后台已经无法使用；但开放接口、支付回调、官网不依赖 Redis，
//     放行会让这些入口恰好在 Redis 故障或被打满时失去全部保护。
//   - 不拒绝：拒绝会把 Redis 变成开放接口、支付回调和配置客户端的单点故障。
//   - 本进程计数按同样的阈值生效，多实例部署时总额度随实例数放大，但仍然有界；熔断期间不再逐个请求等待 Redis 超时。
const (
	redisRetryDelay = 5 * time.Second
	// localMaxKeys 本进程计数最多保留的键数（约 10 MB），平均分给各分片；满载时的处理见 localCounters。
	localMaxKeys = 100_000
	// localShardCount 本进程计数的分片数。每个分片一把锁，Redis 故障期间不同主体的请求不再争同一把全局锁；
	// 一次清理只扫描一个分片（约 1600 个键）。
	localShardCount = 64
	// localPruneInterval 每个分片清理过期窗口的最短间隔。清理按时间触发，不随请求次数增加：满载时也不会每个请求都扫描一遍。
	// 窗口是 1 分钟，5 秒清理一次时过期键最多多留 5 秒。
	localPruneInterval = 5 * time.Second
	// localScopeShareDivisor 一个“类别 + 维度”在每个分片里最多占 1/8 的位置。开放接口一次带公开凭据的 IPv6 请求会在
	// IP、凭据、凭据 + IP 桶、凭据 + 网络桶四个 scope 各建一个键，门禁拒绝后鉴权失败计数又在 IP 桶、网络桶两个 scope
	// 各建一个键；攻击者同时刷满这六个也还剩 1/4 给后台账号、回调等其他 scope。每个 scope 每个进程仍有约 1.2 万个位置。
	localScopeShareDivisor = 8
	// localOverflowLimitFactor scope 份额用完后，新主体共用的溢出计数阈值是单个主体上限的 50 倍：
	// 一个主体的流量占不满它，满载期间新来的正常客户端仍有余量；总量仍然有界。
	localOverflowLimitFactor = 50
	keyPrefix                = "vogo:ratelimit:"
)

// windowScript 先检查全部计数都未达到上限，再一起加一：被拒绝的请求不消耗任何一级的额度，
// 单个账号超限后继续刷也不会挤占同租户其他账号的租户额度。只检查的计数（开放接口的鉴权失败次数）不加一。
// KEYS: 各级计数键；ARGV[1]: 窗口毫秒；ARGV[1+i]: 第 i 个键的上限；ARGV[1+#KEYS+i]: 第 i 个键是否加一（1 加一，0 只检查）。
// 返回 {被拒绝的键序号或 0, 剩余毫秒}。
const windowScript = `
local window = tonumber(ARGV[1])
local count = #KEYS
for i = 1, count do
  local n = tonumber(redis.call('GET', KEYS[i]) or '0')
  if n >= tonumber(ARGV[i + 1]) then
    local ttl = redis.call('PTTL', KEYS[i])
    if ttl < 0 then
      redis.call('PEXPIRE', KEYS[i], window)
      ttl = window
    end
    return {i, ttl}
  end
end
for i = 1, count do
  if ARGV[count + i + 1] == '1' and redis.call('INCR', KEYS[i]) == 1 then
    redis.call('PEXPIRE', KEYS[i], window)
  end
end
return {0, 0}`

// Dimension 是计数维度。
type Dimension string

const (
	DimensionUser       Dimension = "user"
	DimensionTenant     Dimension = "tenant"
	DimensionCredential Dimension = "credential"
	// DimensionCredentialIP 是单个开放接口凭据在单个来源 IP 桶内的次数（只用于 publicKey）。
	DimensionCredentialIP Dimension = "credential_ip"
	// DimensionCredentialNetwork 是单个开放接口凭据在单个来源网络桶（IPv6 /48）内的次数（只用于 publicKey）。
	DimensionCredentialNetwork Dimension = "credential_network"
	DimensionIP                Dimension = "ip"
	// DimensionInvalidCredential 是来源 IP 桶的开放接口鉴权失败次数。
	DimensionInvalidCredential Dimension = "invalid_credential"
	// DimensionInvalidCredentialNetwork 是来源网络桶（IPv6 /48）的开放接口鉴权失败次数。
	DimensionInvalidCredentialNetwork Dimension = "invalid_credential_network"
)

// Subject 是一次请求的调用主体，缺少的字段不参与对应维度的计数。
type Subject struct {
	TenantID       string
	UserID         int64
	ClientIP       string
	CredentialKind CredentialKind
	// Credential 是开放接口凭据的定位标识（Token 的 Key ID 或 publicKey），只以哈希形式进入 Redis 键。
	Credential string
	// TenantScale 是租户的后台额度倍率（租户配额 rate_limit_scale），后台租户额度按它缩放；0 表示按 DefaultTenantScale。
	TenantScale int
}

// Decision 是限流结果。
type Decision struct {
	Allowed    bool
	RetryAfter time.Duration
	Dimension  Dimension
}

type rule struct {
	dimension Dimension
	key       string
	// scope 是“类别 + 维度”，本进程计数满载时同一 scope 的新主体共用一个溢出计数。
	scope string
	limit int
	// checkOnly 为真时只检查是否已达上限，不计数。
	checkOnly bool
}

// Store 是执行限流脚本的 Redis 命令入口。
type Store interface {
	Do(ctx context.Context, command string, args ...any) (*gvar.Var, error)
}

// Limiter 按类别和调用主体做固定窗口计数，计数保存在 Redis，多实例共享。
type Limiter struct {
	store        func() (Store, error)
	now          func() time.Time
	local        *localCounters
	redisRetryAt atomic.Int64
}

// NewLimiter 创建使用给定 Redis 的限流器；store 每次调用时取，便于配置在启动后才就绪。
func NewLimiter(store func() (Store, error)) *Limiter {
	return &Limiter{store: store, now: time.Now, local: newLocalCounters()}
}

var defaultLimiter = NewLimiter(defaultRedis)

// defaultRedis 取默认 Redis；缺少 Redis 配置时 GoFrame 会 panic，这里当作 Redis 不可用处理。
func defaultRedis() (store Store, err error) {
	defer func() {
		if recover() != nil {
			store, err = nil, errRedisUnavailable
		}
	}()
	return g.Redis(), nil
}

// Default 返回使用默认 Redis 的全站限流器。
func Default() *Limiter { return defaultLimiter }

// Allow 为一次请求计数并判断是否放行。
func (l *Limiter) Allow(ctx context.Context, class Class, subject Subject) Decision {
	rules := rulesFor(class, subject)
	if len(rules) == 0 {
		return Decision{Allowed: true}
	}
	return l.evaluate(ctx, rules)
}

// RecordInvalidCredential 为来源 IP 桶和网络桶各记一次开放接口鉴权失败。IP 桶达到 InvalidOpenAPICredentialsPerIP、
// 或网络桶达到 InvalidOpenAPICredentialsPerNetwork 后，Allow 在窗口结束前直接拒绝该来源的开放接口请求，请求不再进入门禁查库。
func (l *Limiter) RecordInvalidCredential(ctx context.Context, clientIP string) {
	l.evaluate(ctx, invalidCredentialRules(clientIP, false))
}

// evaluate 在 Redis 上检查并计数；Redis 不可用时退回本进程计数。
func (l *Limiter) evaluate(ctx context.Context, rules []rule) Decision {
	now := l.now()
	if now.UnixNano() >= l.redisRetryAt.Load() {
		decision, err := l.allowRedis(ctx, rules)
		if err == nil {
			return decision
		}
		if ctx.Err() != nil {
			// 请求已经取消，结果不再重要，也不能因此判定 Redis 故障。
			return Decision{Allowed: true}
		}
		l.redisRetryAt.Store(now.Add(redisRetryDelay).UnixNano())
		g.Log().Warningf(ctx, "限流计数 Redis 不可用，%s 内改用本进程计数 error=%s", redisRetryDelay, safelog.DiagnosticError(err))
	}
	return l.local.take(rules, now, Window)
}

func (l *Limiter) allowRedis(ctx context.Context, rules []rule) (Decision, error) {
	args := make([]any, 0, 3+3*len(rules))
	args = append(args, windowScript, len(rules))
	for _, r := range rules {
		args = append(args, r.key)
	}
	args = append(args, Window.Milliseconds())
	for _, r := range rules {
		args = append(args, r.limit)
	}
	for _, r := range rules {
		consume := 1
		if r.checkOnly {
			consume = 0
		}
		args = append(args, consume)
	}
	store, err := l.store()
	if err != nil {
		return Decision{}, err
	}
	result, err := store.Do(ctx, "EVAL", args...)
	if err != nil {
		return Decision{}, err
	}
	values := result.Interfaces()
	if len(values) != 2 {
		return Decision{}, errUnexpectedReply
	}
	index, remaining := gconv.Int(values[0]), gconv.Int64(values[1])
	if index <= 0 {
		return Decision{Allowed: true}, nil
	}
	if index > len(rules) {
		return Decision{}, errUnexpectedReply
	}
	return Decision{RetryAfter: time.Duration(remaining) * time.Millisecond, Dimension: rules[index-1].dimension}, nil
}

type replyError string

func (e replyError) Error() string { return string(e) }

const (
	errUnexpectedReply  = replyError("限流脚本返回格式不正确")
	errRedisUnavailable = replyError("限流计数 Redis 未配置")
)

// invalidCredentialScope 是开放接口鉴权失败计数的键空间，全部开放接口类别共用同一组按 IP 桶和网络桶的计数。
const invalidCredentialScope = "open.invalid_credential"

// dimensionNetwork 是网络桶计数键里的来源标记，与 IP 桶的 DimensionIP 区分。
const dimensionNetwork = "network"

// hashedKey 拼出计数键；租户、账号、IP 和凭据都只以哈希进入 Redis。
func hashedKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return keyPrefix + hex.EncodeToString(sum[:])
}

// invalidCredentialRules 返回来源 IP 桶和网络桶的开放接口鉴权失败计数；checkOnly 为真时只检查，不计数。
// 网络桶与 IP 桶相同（IPv4、无法解析的地址）时只有 IP 桶一级。
func invalidCredentialRules(clientIP string, checkOnly bool) []rule {
	ipBucket := clientip.Bucket(clientIP)
	rules := []rule{{
		dimension: DimensionInvalidCredential,
		key:       hashedKey(invalidCredentialScope, string(DimensionIP), ipBucket),
		scope:     invalidCredentialScope + "|" + string(DimensionInvalidCredential),
		limit:     InvalidOpenAPICredentialsPerIP,
		checkOnly: checkOnly,
	}}
	if network := clientip.NetworkBucket(clientIP); network != ipBucket {
		rules = append(rules, rule{
			dimension: DimensionInvalidCredentialNetwork,
			key:       hashedKey(invalidCredentialScope, dimensionNetwork, network),
			scope:     invalidCredentialScope + "|" + string(DimensionInvalidCredentialNetwork),
			limit:     InvalidOpenAPICredentialsPerNetwork,
			checkOnly: checkOnly,
		})
	}
	return rules
}

// rulesFor 按类别上限和调用主体生成本次要检查的计数。
func rulesFor(class Class, subject Subject) []rule {
	kind := subject.CredentialKind
	if kind == "" {
		kind = CredentialNone
	}
	limits, ok := LimitsFor(class, kind)
	if !ok {
		return nil
	}
	var rules []rule
	if _, open := openLimits[class]; open {
		// 开放接口先检查来源 IP 桶和网络桶的鉴权失败次数：凭据维度只按格式区分，伪造格式合法的凭据也要在这里被挡住。
		rules = append(rules, invalidCredentialRules(subject.ClientIP, true)...)
	}
	add := func(dimension Dimension, limit int, parts ...string) {
		if limit <= 0 {
			return
		}
		key := hashedKey(append([]string{string(class), string(dimension)}, parts...)...)
		rules = append(rules, rule{dimension: dimension, key: key, scope: string(class) + "|" + string(dimension), limit: limit})
	}
	if subject.TenantID != "" && subject.UserID > 0 {
		add(DimensionUser, limits.PerUser, subject.TenantID, strconv.FormatInt(subject.UserID, 10))
	}
	if subject.TenantID != "" {
		add(DimensionTenant, TenantLimit(limits, subject.TenantScale), subject.TenantID)
	}
	ipBucket := clientip.Bucket(subject.ClientIP)
	if subject.Credential != "" {
		// 先检查“凭据 + 来源 IP 桶”和“凭据 + 来源网络桶”：某个来源到达自己的份额后被拒绝，不再消耗凭据总额度。
		add(DimensionCredentialIP, limits.PerCredentialIP, string(kind), subject.Credential, ipBucket)
		if network := clientip.NetworkBucket(subject.ClientIP); network != ipBucket {
			add(DimensionCredentialNetwork, limits.PerCredentialNetwork, string(kind), subject.Credential, network)
		}
		add(DimensionCredential, limits.PerCredential, string(kind), subject.Credential)
	}
	if limits.PerIP > 0 {
		add(DimensionIP, limits.PerIP, ipBucket)
	}
	return rules
}
