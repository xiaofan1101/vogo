package sessioncache

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
)

// keyPrefix 会员会话缓存键的前缀，完整的键为 vogo:member:session:{租户}:{会员}:{会话}。
const keyPrefix = "vogo:member:session:"

func Key(tenantId string, memberId int64, sessionId string) string {
	return fmt.Sprintf("%s%s:%d:%s", keyPrefix, tenantId, memberId, sessionId)
}

func DeviceIndex(tenant string, id int64) string {
	return fmt.Sprintf("vogo:member:devices:%s:%d", tenant, id)
}

// Remove 同时移除会话和设备索引，避免失效记录占用设备列表的显示名额。
func Remove(ctx context.Context, tenant string, id int64, sid string) error {
	return removeWithStore(ctx, g.Redis(), tenant, id, sid)
}

func removeWithStore(ctx context.Context, store redisScanDeleteStore, tenant string, id int64, sid string) error {
	_, err := store.Do(ctx, "EVAL", `redis.call('ZREM', KEYS[1], ARGV[1]); return redis.call('DEL', KEYS[2])`, 2, DeviceIndex(tenant, id), Key(tenant, id, sid), sid)
	return err
}

func Cleanup(ctx context.Context, tenantId string, memberId int64) {
	if tenantId == "" || memberId <= 0 {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=会员会话参数无效", tenantId, memberId)
		return
	}
	if err := deleteSessionsWithStore(ctx, g.Redis(), tenantId, memberId); err != nil {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=%s", tenantId, memberId, safelog.DiagnosticError(err))
	}
}
