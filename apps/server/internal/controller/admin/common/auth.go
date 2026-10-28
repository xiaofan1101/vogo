package common

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/common"
	"vogo/internal/model"
	"vogo/internal/security/requestorigin"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

var Auth = cAuth{}

type cAuth struct{}

const refreshTokenCookieName = "jwt"

type logoutSessionClaims struct {
	TenantID       string
	UserID         int64
	SessionID      string
	SessionVersion int64
}

// Login 用户登录
func (c *cAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	output, err := systemservice.Auth().Login(ctx, model.LoginInput{Username: req.Username, Password: req.Password, TenantID: req.TenantId})
	if err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Cookie.SetHttpCookie(newRefreshTokenCookie(output.RefreshToken, output.RefreshMaxAge))
	return &v1.LoginRes{
		UserId: output.UserID, TenantId: output.TenantID, Username: output.Username, RealName: output.RealName,
		Avatar: output.Avatar, Roles: output.Roles, AccessToken: output.AccessToken,
		MustChangePassword: output.MustChangePassword, SessionId: output.SessionID,
	}, nil
}

// RefreshToken 刷新 Token
func (c *cAuth) RefreshToken(ctx context.Context, req *v1.RefreshTokenReq) (res *v1.RefreshTokenRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err = validateRefreshRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	refreshTokenStr := r.Cookie.Get(refreshTokenCookieName).String()

	newAccessToken, err := systemservice.Auth().RefreshToken(ctx, refreshTokenStr)
	if err != nil {
		return nil, err
	}

	return &v1.RefreshTokenRes{
		Data:   newAccessToken,
		Status: 0,
	}, nil
}

// Logout 退出登录
func (c *cAuth) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	if err = logout(ctx, ghttp.RequestFromCtx(ctx), systemservice.Online().LogoutSession); err != nil {
		return nil, err
	}
	return &v1.LogoutRes{}, nil
}

type logoutSessionRevoker func(ctx context.Context, tenantId string, userId int64, sessionId string, sessionVersion int64) error

func logout(ctx context.Context, r *ghttp.Request, revoke logoutSessionRevoker) error {
	refreshToken := r.Cookie.Get(refreshTokenCookieName).String()
	// 撤销失败时前端照样清掉本机登录，留着刷新 Cookie 只会让这台电脑上的人还能刷新出新的访问令牌，
	// 所以先让浏览器删掉它；错误响应同样会带上这个 Cookie。撤销失败仍返回错误，不假装成功。
	r.Cookie.SetHttpCookie(newRefreshTokenCookie("", -1))

	// 登出接口是幂等的：优先使用 AccessToken，无可用 AccessToken 时使用 HttpOnly 刷新 Cookie 定位会话。
	identity, ok := logoutSessionIdentity(ctx, r.GetHeader("Authorization"), refreshToken)
	if !ok {
		return nil
	}
	return revoke(ctx, identity.TenantID, identity.UserID, identity.SessionID, identity.SessionVersion)
}

func logoutSessionIdentity(ctx context.Context, authHeader, refreshToken string) (identity logoutSessionClaims, ok bool) {
	parts := strings.Fields(authHeader)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		if claims, err := utility.ParseAccessToken(ctx, parts[1]); err == nil {
			return logoutSessionClaims{
				TenantID:       claims.TenantId,
				UserID:         claims.UserId,
				SessionID:      claims.SessionId,
				SessionVersion: claims.SessionVersion,
			}, true
		}
	}
	if claims, err := utility.ParseRefreshToken(ctx, refreshToken); err == nil && len(claims.Audience) == 1 {
		if parsedUserID, parseErr := strconv.ParseInt(claims.Subject, 10, 64); parseErr == nil && parsedUserID > 0 {
			return logoutSessionClaims{
				TenantID:       claims.Audience[0],
				UserID:         parsedUserID,
				SessionID:      claims.ID,
				SessionVersion: claims.SessionVersion,
			}, true
		}
	}
	return logoutSessionClaims{}, false
}

func validateRefreshRequestOrigin(ctx context.Context, request *ghttp.Request) error {
	if request == nil || !requestorigin.IsTrustedRequest(ctx, request.Request) {
		return gerror.NewCode(gcode.CodeSecurityReason, "刷新令牌请求来源不受信任")
	}
	return nil
}

func newRefreshTokenCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     refreshTokenCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}

// GetAccessCodes 获取权限码
func (c *cAuth) GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res v1.GetAccessCodesRes, err error) {
	codes, err := systemservice.Auth().GetAccessCodes(ctx)
	if err != nil {
		return nil, err
	}
	return v1.GetAccessCodesRes(codes), nil
}
