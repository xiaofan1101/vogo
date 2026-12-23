package session

import (
	"context"

	"vogo/internal/library/bizctx"
	systemaccess "vogo/internal/service/system/access"
)

// ValidateAdminStreamSession 后台长连接（收件箱推送、任务执行日志推送等 SSE）只在建立时经过鉴权中间件；心跳时用它按同样的规则
// 复核当前账号的在线会话标记（退出登录、被踢下线）、会话版本、身份源和账号状态，任一失效即返回错误，连接随之结束。
// sessionId、sessionVersion 取自建立连接时鉴权中间件写入请求上下文的值。
func ValidateAdminStreamSession(ctx context.Context, sessionId string, sessionVersion int64) error {
	tenantId, userId := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	active, err := onlineSvc.MatchSession(ctx, tenantId, userId, sessionId)
	if err != nil {
		return err
	}
	if !active {
		return systemaccess.AuthSessionExpiredError()
	}
	return ValidateAdminCSVExportActor(ctx, tenantId, userId, sessionVersion)
}

var onlineSvc = New()
