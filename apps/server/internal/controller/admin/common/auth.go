package common

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/common"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/requestorigin"
	"vogo/internal/library/token"
	"vogo/internal/model"
	systemauth "vogo/internal/service/system/auth"
	systemsession "vogo/internal/service/system/session"
)

var Auth = cAuth{}

type cAuth struct{}

type logoutSessionClaims struct {
	TenantID       string
	UserID         int64
	SessionID      string
	SessionVersion int64
}

// Login 用户登录。账号开启了二次验证时只返回票据，凭票据调用 VerifyMfa 完成登录。
func (c *cAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	output, err := systemauth.Auth().Login(ctx, model.LoginInput{
		Username: req.Username, Password: req.Password, TenantID: req.TenantId,
		CaptchaID: req.CaptchaId, CaptchaAnswer: req.CaptchaAnswer,
	})
	if err != nil {
		return nil, err
	}
	return mapLoginOutput(output), nil
}

// VerifyMfa 登录第二步：提交票据和动态码或恢复码，通过后签发令牌。
func (c *cAuth) VerifyMfa(ctx context.Context, req *v1.LoginMfaReq) (res *v1.LoginRes, err error) {
	output, err := systemauth.Auth().VerifyLoginMfa(ctx, model.LoginMfaInput{Ticket: req.Ticket, Code: req.Code})
	if err != nil {
		return nil, err
	}
	return mapLoginOutput(output), nil
}

// mapLoginOutput 待二次验证时只返回票据和租户，不返回账号资料。
func mapLoginOutput(output *model.LoginOutput) *v1.LoginRes {
	if output.MfaRequired {
		return &v1.LoginRes{TenantId: output.TenantID, MfaRequired: true, MfaTicket: output.MfaTicket, Roles: []string{}}
	}
	return &v1.LoginRes{
		UserId: output.UserID, TenantId: output.TenantID, Username: output.Username, RealName: output.RealName,
		Roles: output.Roles, AccessToken: output.AccessToken,
		MustChangePassword: output.MustChangePassword, PasswordExpired: output.PasswordExpired, MfaSetupRequired: output.MfaSetupRequired, SessionId: output.SessionID,
	}
}

// Logout 退出登录
func (c *cAuth) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	if err = logout(ctx, ghttp.RequestFromCtx(ctx), systemsession.Online().LogoutSession); err != nil {
		return nil, err
	}
	return &v1.LogoutRes{}, nil
}

// UnlockScreen 锁屏解锁：核对当前账号的登录密码。
func (c *cAuth) UnlockScreen(ctx context.Context, req *v1.UnlockScreenReq) (res *v1.UnlockScreenRes, err error) {
	if err = systemauth.Auth().UnlockScreen(ctx, req.Password); err != nil {
		return nil, err
	}
	return &v1.UnlockScreenRes{}, nil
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

// GetAccessCodes 获取权限码
func (c *cAuth) GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res v1.GetAccessCodesRes, err error) {
	codes, err := systemauth.Auth().GetAccessCodes(ctx)
	if err != nil {
		return nil, err
	}
	return v1.GetAccessCodesRes(codes), nil
}
