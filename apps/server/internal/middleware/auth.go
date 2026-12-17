package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/token"
	systemsession "vogo/internal/service/system/session"
)

// AdminAuth 后台管理认证中间件
func AdminAuth(r *ghttp.Request) {
	ctx := r.GetCtx()

	authHeader := r.GetHeader("Authorization")
	if authHeader == "" {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.not_logged_in"))
		return
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		r.SetError(inputerror.New(consts.CodeInvalidToken, "auth.token_malformed"))
		return
	}

	claims, err := token.ParseAccessToken(ctx, parts[1])
	if err != nil {
		r.SetError(inputerror.New(consts.CodeTokenExpired, "auth.token_invalid"))
		return
	}

	r.SetCtxVar(consts.CtxKeyUserId, claims.UserId)
	r.SetCtxVar(consts.CtxKeyUsername, claims.Username)
	r.SetCtxVar(consts.CtxKeyTenantId, claims.TenantId)
	r.SetCtxVar(consts.CtxKeyRoleIds, claims.RoleIds)
	r.SetCtxVar(consts.CtxKeySessionVersion, claims.SessionVersion)
	r.SetCtxVar(consts.CtxKeySessionId, claims.SessionId)
	syncBusinessContext(r, bizctx.Values{
		PasswordChangeRequestID: claims.PasswordChangeRequestID,
		TenantID:                claims.TenantId,
		UserID:                  claims.UserId,
		Username:                claims.Username,
	})

	// 检查 token 绑定的会话是否仍然有效。
	if !systemsession.Online().MatchSession(ctx, claims.TenantId, claims.UserId, claims.SessionId) {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}

	r.Middleware.Next()
}
