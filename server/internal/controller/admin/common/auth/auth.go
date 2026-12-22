package auth

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	authv1 "vogo/api/admin/common/auth/v1"
	"vogo/internal/library/browsersession"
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
func mapLoginOutput(ctx context.Context, output *model.LoginOutput) (*authv1.LoginRes, error) {
	if output.MfaRequired {
		return &authv1.LoginRes{TenantId: output.TenantID, MfaRequired: true, MfaTicket: output.MfaTicket, Roles: []string{}}, nil
	}
	if err := browsersession.Admin.Issue(ctx, output.AccessToken); err != nil {
		return nil, err
	}
	return &authv1.LoginRes{
		UserId: output.UserID, TenantId: output.TenantID, Username: output.Username, RealName: output.RealName,
		Roles:              output.Roles,
		MustChangePassword: output.MustChangePassword, PasswordExpired: output.PasswordExpired, MfaSetupRequired: output.MfaSetupRequired,
	}, nil
}

type logoutSessionRevoker func(ctx context.Context, tenantId string, userId int64, sessionId string, sessionVersion int64) error

// 即使服务端会话已失效或撤销失败，也让浏览器立即删除本次退出对应的 Cookie。
func logout(ctx context.Context, r *ghttp.Request, revoke logoutSessionRevoker) error {
	browsersession.Admin.Clear(r)
	identity, ok := logoutSessionIdentity(ctx, browsersession.Admin.Token(r.Request))
	if !ok {
		return nil
	}
	return revoke(ctx, identity.TenantID, identity.UserID, identity.SessionID, identity.SessionVersion)
}

func logoutSessionIdentity(ctx context.Context, raw string) (identity logoutSessionClaims, ok bool) {
	claims, err := token.ParseAccessToken(ctx, raw)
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
