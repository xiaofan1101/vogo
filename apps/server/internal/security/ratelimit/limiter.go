package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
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
	// localMaxKeys 本进程计数最多保留的键数（约 10 MB），满了先清理过期窗口，仍然满时新键不计数，避免内存无限增长。
	localMaxKeys = 100_000
	keyPrefix    = "vogo:ratelimit:"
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
	DimensionIP         Dimension = "ip"
	// DimensionInvalidCredential 是来源 IP 桶的开放接口鉴权失败次数。
	DimensionInvalidCredential Dimension = "invalid_credential"
)

// Subject 是一次请求的调用主体，缺少的字段不参与对应维度的计数。
type Subject struct {
	TenantID       string
	UserID         int64
	ClientIP       string
	CredentialKind CredentialKind
	// Credential 是开放接口凭据的定位标识（Token 的 Key ID 或 publicKey），只以哈希形式进入 Redis 键。
	Credential string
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
	limit     int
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

// RecordInvalidCredential 为来源 IP 桶记一次开放接口鉴权失败。达到 InvalidOpenAPICredentialsPerIP 后，
// Allow 在窗口结束前直接拒绝该 IP 桶的开放接口请求，请求不再进入门禁查库。
func (l *Limiter) RecordInvalidCredential(ctx context.Context, clientIP string) {
	l.evaluate(ctx, []rule{invalidCredentialRule(clientIP, false)})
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

// invalidCredentialScope 是开放接口鉴权失败计数的键空间，全部开放接口类别共用同一个按 IP 桶的计数。
const invalidCredentialScope = "open.invalid_credential"

// hashedKey 拼出计数键；租户、账号、IP 和凭据都只以哈希进入 Redis。
func hashedKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return keyPrefix + hex.EncodeToString(sum[:])
}

// invalidCredentialRule 返回来源 IP 桶的开放接口鉴权失败计数；checkOnly 为真时只检查，不计数。
func invalidCredentialRule(clientIP string, checkOnly bool) rule {
	return rule{
		dimension: DimensionInvalidCredential,
		key:       hashedKey(invalidCredentialScope, string(DimensionIP), clientip.Bucket(clientIP)),
		limit:     InvalidOpenAPICredentialsPerIP,
		checkOnly: checkOnly,
	}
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
		// 开放接口先检查来源 IP 桶的鉴权失败次数：凭据维度只按格式区分，伪造格式合法的凭据也要在这里被挡住。
		rules = append(rules, invalidCredentialRule(subject.ClientIP, true))
	}
	add := func(dimension Dimension, limit int, parts ...string) {
		if limit <= 0 {
			return
		}
		key := hashedKey(append([]string{string(class), string(dimension)}, parts...)...)
		rules = append(rules, rule{dimension: dimension, key: key, limit: limit})
	}
	if subject.TenantID != "" && subject.UserID > 0 {
		add(DimensionUser, limits.PerUser, subject.TenantID, strconv.FormatInt(subject.UserID, 10))
	}
	if subject.TenantID != "" {
		add(DimensionTenant, limits.PerTenant, subject.TenantID)
	}
	if subject.Credential != "" {
		add(DimensionCredential, limits.PerCredential, string(kind), subject.Credential)
	}
	if limits.PerIP > 0 {
		add(DimensionIP, limits.PerIP, clientip.Bucket(subject.ClientIP))
	}
	return rules
}

// localCounters 是 Redis 不可用时的本进程固定窗口计数，语义与 windowScript 一致。
type localCounters struct {
	mu      sync.Mutex
	windows map[string]localWindow
}

type localWindow struct {
	count   int
	resetAt time.Time
}

func newLocalCounters() *localCounters {
	return &localCounters{windows: make(map[string]localWindow)}
}

func (c *localCounters) take(rules []rule, now time.Time, window time.Duration) Decision {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range rules {
		current, ok := c.windows[r.key]
		if ok && now.Before(current.resetAt) && current.count >= r.limit {
			return Decision{RetryAfter: current.resetAt.Sub(now), Dimension: r.dimension}
		}
	}
	if len(c.windows) >= localMaxKeys {
		c.pruneExpired(now)
	}
	for _, r := range rules {
		if r.checkOnly {
			continue
		}
		current, ok := c.windows[r.key]
		if !ok && len(c.windows) >= localMaxKeys {
			continue
		}
		if !ok || !now.Before(current.resetAt) {
			current = localWindow{resetAt: now.Add(window)}
		}
		current.count++
		c.windows[r.key] = current
	}
	return Decision{Allowed: true}
}

func (c *localCounters) pruneExpired(now time.Time) {
	for key, current := range c.windows {
		if !now.Before(current.resetAt) {
			delete(c.windows, key)
		}
	}
}
