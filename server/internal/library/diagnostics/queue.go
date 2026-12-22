package diagnostics

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

const (
	// requestsKey 是 Redis 里待领取的采集请求，字段是「对象类型|租户|对象编号|采集编号」，值是采集参数。
	requestsKey = "vogo:diagnostics:requests"
	// requestsTTL 是待领取请求哈希的过期时间：远长于最长的采集时长（MaxSeconds），只用来清理残留。
	requestsTTL = time.Hour
	// pendingCacheTTL 是 Agent 网关缓存待领取请求的时间：网关每秒为每个连接的 Agent 查一次命令，
	// 缓存后每个网关进程每 2 秒只读一次 Redis。
	pendingCacheTTL = 2 * time.Second
)

// Request 是一个待领取的采集请求。
type Request struct {
	TenantID     string        `json:"-"`
	TargetType   TargetType    `json:"-"`
	TargetID     string        `json:"-"`
	ID           string        `json:"-"`
	ProfileTypes []ProfileType `json:"profileTypes"`
	Seconds      int           `json:"seconds"`
	Deadline     time.Time     `json:"deadline"`
}

// RequestFor 返回一条采集说明对应的请求。
func RequestFor(record Record) Request {
	return Request{
		TenantID: record.TenantID, TargetType: record.TargetType, TargetID: record.TargetID, ID: record.ID,
		ProfileTypes: record.ProfileTypes, Seconds: record.Seconds, Deadline: record.Deadline,
	}
}

func (r Request) field() string {
	return strings.Join([]string{string(r.TargetType), r.TenantID, r.TargetID, r.ID}, "|")
}

func parseRequest(field, value string) (Request, bool) {
	parts := strings.Split(field, "|")
	if len(parts) != 4 {
		return Request{}, false
	}
	request := Request{TargetType: TargetType(parts[0]), TenantID: parts[1], TargetID: parts[2], ID: parts[3]}
	if err := json.Unmarshal([]byte(value), &request); err != nil {
		return Request{}, false
	}
	types, ok := NormalizeTypes(request.ProfileTypes)
	if !ok || len(types) != len(request.ProfileTypes) {
		return Request{}, false
	}
	return request, true
}

// enqueueScript 写入一个请求并延长哈希的过期时间。
const enqueueScript = `redis.call('HSET',KEYS[1],ARGV[1],ARGV[2])
redis.call('PEXPIRE',KEYS[1],ARGV[3])
return 1`

// Enqueue 登记一个待领取的请求。
func Enqueue(ctx context.Context, request Request) error {
	value, err := json.Marshal(request)
	if err != nil {
		return err
	}
	// 每次登记都把整个哈希的过期时间往后推：正常的请求几秒内就被领取或撤回，过期只清理没人处理的残留。
	_, err = g.Redis().Do(ctx, "EVAL", enqueueScript, 1, requestsKey, request.field(), string(value), requestsTTL.Milliseconds())
	return err
}

// Claim 领取一个请求：从 Redis 删掉它，删成功的一方负责采集；返回 false 表示已被领取或已撤回。
func Claim(ctx context.Context, request Request) (bool, error) {
	value, err := g.Redis().Do(ctx, "HDEL", requestsKey, request.field())
	if err != nil {
		return false, err
	}
	forgetCached(request)
	return value.Int() == 1, nil
}

// Withdraw 撤回一个还没被领取的请求（删除采集时调用）。
func Withdraw(ctx context.Context, request Request) error {
	_, err := Claim(ctx, request)
	return err
}

// Pending 返回发给某类对象的待领取请求，顺带删掉过了期限的请求。
func Pending(ctx context.Context, targetType TargetType, now time.Time) ([]Request, error) {
	all, err := loadPending(ctx, now)
	if err != nil {
		return nil, err
	}
	result := make([]Request, 0, len(all))
	for _, request := range all {
		if request.TargetType == targetType {
			result = append(result, request)
		}
	}
	return result, nil
}

func loadPending(ctx context.Context, now time.Time) ([]Request, error) {
	value, err := g.Redis().Do(ctx, "HGETALL", requestsKey)
	if err != nil {
		return nil, err
	}
	result := make([]Request, 0)
	for field, raw := range value.MapStrStr() {
		request, ok := parseRequest(field, raw)
		if !ok || now.After(request.Deadline) {
			if _, delErr := g.Redis().Do(ctx, "HDEL", requestsKey, field); delErr != nil {
				g.Log().Warningf(ctx, "删除过期诊断采集请求失败 field=%s error=%s", field, safelog.DiagnosticError(delErr))
			}
			continue
		}
		result = append(result, request)
	}
	return result, nil
}

// pendingCache 是 Agent 网关进程内的待领取请求缓存。
var pendingCache struct {
	mu       sync.Mutex
	loadedAt time.Time
	requests []Request
}

// PendingForAgent 返回发给某台 Agent 的待领取请求，数据来自最多 2 秒前的缓存。
func PendingForAgent(ctx context.Context, tenantID, agentRecordID string, now time.Time) ([]Request, error) {
	pendingCache.mu.Lock()
	defer pendingCache.mu.Unlock()
	if now.Sub(pendingCache.loadedAt) >= pendingCacheTTL || now.Before(pendingCache.loadedAt) {
		requests, err := Pending(ctx, TargetAgent, now)
		if err != nil {
			return nil, err
		}
		pendingCache.requests, pendingCache.loadedAt = requests, now
	}
	var result []Request
	for _, request := range pendingCache.requests {
		if request.TenantID == tenantID && request.TargetID == agentRecordID && !now.After(request.Deadline) {
			result = append(result, request)
		}
	}
	return result, nil
}

// forgetCached 把已领取的请求从网关缓存里去掉，避免缓存刷新前重复下发。
func forgetCached(request Request) {
	pendingCache.mu.Lock()
	defer pendingCache.mu.Unlock()
	kept := make([]Request, 0, len(pendingCache.requests))
	for _, cached := range pendingCache.requests {
		if cached.field() != request.field() {
			kept = append(kept, cached)
		}
	}
	pendingCache.requests = kept
}
