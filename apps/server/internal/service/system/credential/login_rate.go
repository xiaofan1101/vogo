package credential

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/inputerror"
)

const (
	CurrentPasswordAccountLimit = 5
	currentPasswordIPLimit      = 30
	LocalLoginAccountLimit      = 10
	LocalLoginIPLimit           = 60
)

// AccountAtClientIP 匿名登录的账号计数按“账号 + IP”分开：同一 IP 对同一账号的尝试受限，其他 IP 上的账号主人不受影响，
// 匿名请求锁不住别人的账号。分散到多个 IP 的猜测由每个 IP 的阈值、失败锁定和密码强度策略限制。IPv6 按 /64 计为一个 IP。
func AccountAtClientIP(ctx context.Context, account string) string {
	return account + "@" + clientip.Bucket(bizctx.ClientIP(ctx))
}

// countAttempt 给每个计数加一，任一超过上限时返回 tooFrequentKey 对应的提示。
func countAttempt(ctx context.Context, entries []rateEntry, tooFrequentKey string) error {
	for _, entry := range entries {
		value, err := g.Redis().Do(ctx, "EVAL", `local n=redis.call('INCR',KEYS[1]);if n==1 then redis.call('EXPIRE',KEYS[1],ARGV[1]) end;return n`, 1, entry.redisKey(), entry.ttl)
		if err != nil {
			return inputerror.Invalid("auth.login_unavailable")
		}
		if value.Int() > entry.limit {
			return inputerror.Invalid(tooFrequentKey)
		}
	}
	return nil
}

func IdentityHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func LocalLoginRate(ctx context.Context, tenant, username string) error {
	return LoginRate(ctx, tenant, "local", AccountAtClientIP(ctx, username), LocalLoginIPLimit, LocalLoginAccountLimit)
}

// LoginRate 限制同一 IP 和同一账号的尝试；account 为空时只按 IP 限制，ipLimit 不大于 0 时只按账号限制。
// Redis 计数在多个服务实例间共享，键里只保存哈希。IP 额度不分租户，换一个租户域名拿不到新的额度；IPv6 按 /64 计为一个 IP。
// 账号属于租户，账号计数仍按租户区分。
func LoginRate(ctx context.Context, tenant, kind, account string, ipLimit, accountLimit int) error {
	return countAttempt(ctx, rateEntries(ctx, tenant, kind, account, ipLimit, accountLimit), "auth.login_too_frequent")
}

// rateEntries 列出一次尝试要计的数：同一 IP（每分钟）和同一账号（每 5 分钟）。
func rateEntries(ctx context.Context, tenant, kind, account string, ipLimit, accountLimit int) []rateEntry {
	entries := []rateEntry{}
	if ipLimit > 0 {
		entries = append(entries, rateEntry{"ip:" + kind + ":" + clientip.Bucket(bizctx.ClientIP(ctx)), ipLimit, 60})
	}
	if account != "" {
		entries = append(entries, rateEntry{tenant + ":account:" + kind + ":" + account, accountLimit, 300})
	}
	return entries
}

// rateEntry 是一个限流计数：Redis 键（哈希前的原文）、上限和计数窗口（秒）。
type rateEntry struct {
	key        string
	limit, ttl int
}

func (e rateEntry) redisKey() string {
	return "vogo:identity:rate:" + IdentityHash(e.key)
}
