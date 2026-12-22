package logforward

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

// pendingKey 是 Redis 里「哪些租户的哪种日志有新内容」的集合，成员是「租户|日志种类」。
const pendingKey = "vogo:log-forward:pending"

// pendingTTL 是登记集合的过期时间：推送程序每秒取走，正常不会留这么久；推送程序停着时过期丢掉的登记由每分钟的全量核对补上。
const pendingTTL = 10 * time.Minute

// markScript 登记一个成员并延长集合的过期时间，一次往返。
const markScript = `redis.call('SADD',KEYS[1],ARGV[1])
redis.call('PEXPIRE',KEYS[1],ARGV[2])
return 1`

// activeKey 由推送主节点每次读完外发目标后写入：有没有启用的外发目标（"1"、"0"）。没有目标时各节点写日志不再登记，
// 省掉每条日志一次 Redis 调用。键不存在（主节点还没读过、Redis 重启）时按有目标处理，照常登记。
const activeKey = "vogo:log-forward:active"

// activeRecheck 是各节点重新读 activeKey 的间隔；新建目标后最多这么久开始登记，这期间的日志由每分钟的全量核对补上。
const activeRecheck = 5 * time.Second

var activeState struct {
	sync.Mutex
	checked time.Time
	active  bool
}

// SetActive 由推送主节点在读完外发目标后调用，ttl 要长于主节点重新读目标的间隔。
func SetActive(ctx context.Context, active bool, ttl time.Duration) {
	value := "0"
	if active {
		value = "1"
	}
	if _, err := g.Redis().Do(ctx, "SET", activeKey, value, "PX", ttl.Milliseconds()); err != nil {
		g.Log().Warningf(ctx, "登记日志外发目标状态失败 error=%s", safelog.DiagnosticError(err))
	}
}

// anyTarget 判断现在有没有启用的外发目标；每 activeRecheck 读一次 Redis，读失败按有处理。
func anyTarget(ctx context.Context) bool {
	activeState.Lock()
	defer activeState.Unlock()
	if !activeState.checked.IsZero() && time.Since(activeState.checked) < activeRecheck {
		return activeState.active
	}
	value, err := g.Redis().Do(ctx, "GET", activeKey)
	activeState.active = err != nil || value.IsNil() || value.String() != "0"
	activeState.checked = time.Now()
	return activeState.active
}

// pendingBatch 是推送程序每次从集合里取走的最大成员数。
const pendingBatch = 1000

// Pending 是一个有新日志的（租户、日志种类）。
type Pending struct {
	TenantID string
	Type     LogType
}

// MarkNew 登记某租户某种日志有新内容，推送程序每秒取走后去读。写日志的地方在写入后调用；可以在事务提交前调用，
// 推送程序会对刚登记的租户连续读几秒。登记失败只记服务器日志、不影响业务：推送程序每 60 秒全量核对一次，会补上。
func MarkNew(ctx context.Context, tenantID string, logType LogType) {
	if tenantID == "" || !anyTarget(ctx) {
		return
	}
	if _, err := g.Redis().Do(ctx, "EVAL", markScript, 1, pendingKey, tenantID+"|"+string(logType), pendingTTL.Milliseconds()); err != nil {
		g.Log().Warningf(ctx, "登记待外发日志失败 tenant=%s type=%s error=%s", tenantID, logType, safelog.DiagnosticError(err))
	}
}

// TakePending 取走当前全部登记。
func TakePending(ctx context.Context) ([]Pending, error) {
	var out []Pending
	for {
		value, err := g.Redis().Do(ctx, "SPOP", pendingKey, pendingBatch)
		if err != nil {
			return out, err
		}
		members := value.Strings()
		for _, member := range members {
			tenantID, logType, ok := strings.Cut(member, "|")
			if ok && LogType(logType).Valid() {
				out = append(out, Pending{TenantID: tenantID, Type: LogType(logType)})
			}
		}
		if len(members) < pendingBatch {
			return out, nil
		}
	}
}
