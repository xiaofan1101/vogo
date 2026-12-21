package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/browsersession"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/token"
)

// AdminAuth 后台管理认证中间件
func AdminAuth(r *ghttp.Request) {
	ctx := r.GetCtx()

	raw := browsersession.Admin.Token(r.Request)
	if raw == "" {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.not_logged_in"))
		return
	}

	claims, err := token.ParseAccessToken(ctx, raw)
	if err != nil {
		r.SetError(inputerror.New(consts.CodeTokenExpired, "auth.token_invalid"))
		return
	}

	r.SetCtxVar(consts.CtxKeyUserId, claims.UserId)
	r.SetCtxVar(consts.CtxKeyUsername, claims.Username)
	r.SetCtxVar(consts.CtxKeyTenantId, claims.TenantId)
	r.SetCtxVar(consts.CtxKeySessionVersion, claims.SessionVersion)
	r.SetCtxVar(consts.CtxKeySessionId, claims.SessionId)
	syncBusinessContext(r, bizctx.Values{
		PasswordChangeRequestID: claims.PasswordChangeRequestID,
		TenantID:                claims.TenantId,
		UserID:                  claims.UserId,
		Username:                claims.Username,
	})

	// 检查 token 绑定的会话是否仍然有效。
	if !onlineSvc.MatchSession(ctx, claims.TenantId, claims.UserId, claims.SessionId) {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}

	r.Middleware.Next()
}
