package logforward

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

// pendingKey 是 Redis 里「哪些租户的哪种日志有新内容」的集合，成员是「租户|日志种类」。
const pendingKey = "vogo:log-forward:pending"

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
	if tenantID == "" {
		return
	}
	if _, err := g.Redis().Do(ctx, "SADD", pendingKey, tenantID+"|"+string(logType)); err != nil {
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
