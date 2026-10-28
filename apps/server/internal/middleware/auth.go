package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

// AdminAuth 后台管理认证中间件
func AdminAuth(r *ghttp.Request) {
	ctx := r.GetCtx()

	authHeader := r.GetHeader("Authorization")
	if authHeader == "" {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录"))
		return
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "无效的 Token 格式"))
		return
	}

	claims, err := utility.ParseAccessToken(ctx, parts[1])
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeTokenExpired, "", nil), "Token 已过期或无效"))
		return
	}

	r.SetCtxVar(consts.CtxKeyUserId, claims.UserId)
	r.SetCtxVar(consts.CtxKeyUsername, claims.Username)
	r.SetCtxVar(consts.CtxKeyTenantId, claims.TenantId)
	r.SetCtxVar(consts.CtxKeyRoleIds, claims.RoleIds)
	r.SetCtxVar(consts.CtxKeySessionVersion, claims.SessionVersion)
	r.SetCtxVar(consts.CtxKeySessionId, claims.SessionId)
	syncBusinessContext(r, bizctx.Values{
		TenantID: claims.TenantId,
		UserID:   claims.UserId,
		Username: claims.Username,
	})

	// 检查 token 绑定的会话是否仍然有效。
	if !systemservice.Online().MatchSession(ctx, claims.TenantId, claims.UserId, claims.SessionId) {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "会话已过期，请重新登录"))
		return
	}

	r.Middleware.Next()
}
