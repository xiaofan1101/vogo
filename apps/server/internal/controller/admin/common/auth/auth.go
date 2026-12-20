package auth

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	authv1 "vogo/api/admin/common/auth/v1"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/requestorigin"
	"vogo/internal/library/token"
	"vogo/internal/model"
)

type logoutSessionClaims struct {
	TenantID       string
	UserID         int64
	SessionID      string
	SessionVersion int64
}

// mapLoginOutput 待二次验证时只返回票据和租户，不返回账号资料。
func mapLoginOutput(output *model.LoginOutput) *authv1.LoginRes {
	if output.MfaRequired {
		return &authv1.LoginRes{TenantId: output.TenantID, MfaRequired: true, MfaTicket: output.MfaTicket, Roles: []string{}}
	}
	return &authv1.LoginRes{
		UserId: output.UserID, TenantId: output.TenantID, Username: output.Username, RealName: output.RealName,
		Roles: output.Roles, AccessToken: output.AccessToken,
		MustChangePassword: output.MustChangePassword, PasswordExpired: output.PasswordExpired, MfaSetupRequired: output.MfaSetupRequired, SessionId: output.SessionID,
	}
}

type logoutSessionRevoker func(ctx context.Context, tenantId string, userId int64, sessionId string, sessionVersion int64) error

// logout 只按请求里的访问令牌撤销会话。会话在服务端的有效期与访问令牌相同，令牌过期时会话也已失效，没有可撤销的；
// 没有刷新令牌，也不从 Cookie 定位会话。撤销失败返回错误，前端照样清掉本机登录并提示。
func logout(ctx context.Context, r *ghttp.Request, revoke logoutSessionRevoker) error {
	identity, ok := logoutSessionIdentity(ctx, r.GetHeader("Authorization"))
	if !ok {
		return nil
	}
	return revoke(ctx, identity.TenantID, identity.UserID, identity.SessionID, identity.SessionVersion)
}

func logoutSessionIdentity(ctx context.Context, authHeader string) (identity logoutSessionClaims, ok bool) {
	parts := strings.Fields(authHeader)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return logoutSessionClaims{}, false
	}
	claims, err := token.ParseAccessToken(ctx, parts[1])
	if err != nil {
		return logoutSessionClaims{}, false
	}
	return logoutSessionClaims{
		TenantID:       claims.TenantId,
		UserID:         claims.UserId,
		SessionID:      claims.SessionId,
		SessionVersion: claims.SessionVersion,
	}, true
}

// validateIdentityRequestOrigin 企业身份登录的浏览器入口只接受服务端信任的请求来源。
func validateIdentityRequestOrigin(ctx context.Context, request *ghttp.Request) error {
	if request == nil || !requestorigin.IsTrustedRequest(ctx, request.Request) {
		return inputerror.New(gcode.CodeSecurityReason.Code(), "access.auth_origin_untrusted")
	}
	return nil
}

const identityBrowserCookie = "vogo_identity_browser"

func identityLoginResponse(out *model.LoginOutput) authv1.LoginRes {
	return *mapLoginOutput(out)
}
