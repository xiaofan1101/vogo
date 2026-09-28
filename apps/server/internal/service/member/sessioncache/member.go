package sessioncache

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
	"vogo/internal/sessioncache"
)

func Key(tenantId string, memberId int64, sessionId string) string {
	return fmt.Sprintf("portal:member:session:%s:%d:%s", tenantId, memberId, sessionId)
}

func Cleanup(ctx context.Context, tenantId string, memberId int64) {
	if tenantId == "" || memberId <= 0 {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=会员会话参数无效", tenantId, memberId)
		return
	}
	if err := sessioncache.DeleteByPattern(ctx, Key(tenantId, memberId, "*")); err != nil {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=%s", tenantId, memberId, safelog.DiagnosticError(err))
	}
}
