package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
)

func portalMemberSessionKey(tenantId string, memberId int64, sessionId string) string {
	return fmt.Sprintf("portal:member:session:%s:%d:%s", tenantId, memberId, sessionId)
}

func portalMemberSessionValueMatches(stored, current string) bool {
	return stored != "" && current != "" && stored == current
}

func (s *sMember) savePortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string, ttlSeconds int) error {
	if tenantId == "" || memberId <= 0 || sessionId == "" || ttlSeconds <= 0 {
		return fmt.Errorf("会员会话参数无效")
	}
	return g.Redis().SetEX(ctx, portalMemberSessionKey(tenantId, memberId, sessionId), sessionId, int64(ttlSeconds))
}

func (s *sMember) matchPortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string) bool {
	if tenantId == "" || memberId <= 0 || sessionId == "" {
		return false
	}
	value, err := g.Redis().Get(ctx, portalMemberSessionKey(tenantId, memberId, sessionId))
	if err != nil {
		g.Log().Warningf(ctx, "读取会员会话失败 error=%s", safelog.DiagnosticError(err))
		return false
	}
	return portalMemberSessionValueMatches(value.String(), sessionId)
}

func (s *sMember) cleanupPortalMemberSessions(ctx context.Context, tenantId string, memberId int64) {
	if tenantId == "" || memberId <= 0 {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=会员会话参数无效", tenantId, memberId)
		return
	}
	if err := deleteRedisKeysByPattern(ctx, portalMemberSessionKey(tenantId, memberId, "*")); err != nil {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=%s", tenantId, memberId, safelog.DiagnosticError(err))
	}
}
