package common

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/common"
	"vogo/internal/service"
	"vogo/utility"
)

var Auth = cAuth{}

type cAuth struct{}

// Login 用户登录
func (c *cAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	res, err = service.Auth().Login(ctx, req)
	if err != nil {
		return
	}

	// 生成 RefreshToken 并设置到 Cookie
	r := ghttp.RequestFromCtx(ctx)
	refreshToken, err := service.Auth().GenerateRefreshToken(ctx, res.UserId, res.TenantId, res.SessionId)
	if err != nil {
		return nil, err
	}

	r.Cookie.SetHttpCookie(&http.Cookie{
		Name:     "jwt",
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   service.Auth().RefreshTokenMaxAgeSecondsForTenant(ctx, res.TenantId),
	})

	return
}

// RefreshToken 刷新 Token
func (c *cAuth) RefreshToken(ctx context.Context, req *v1.RefreshTokenReq) (res *v1.RefreshTokenRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	refreshTokenStr := r.Cookie.Get("jwt").String()

	newAccessToken, err := service.Auth().RefreshToken(ctx, refreshTokenStr)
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
	r := ghttp.RequestFromCtx(ctx)
	r.Cookie.SetHttpCookie(&http.Cookie{
		Name:     "jwt",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})

	// 登出接口是幂等的：无 token 时只清 Cookie；有 token 时顺手清理在线会话。
	authHeader := r.GetHeader("Authorization")
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) == 2 && parts[0] == "Bearer" {
		claims, parseErr := utility.ParseAccessToken(ctx, parts[1])
		if parseErr == nil {
			if removeErr := service.Online().RemoveSession(ctx, claims.TenantId, claims.UserId); removeErr != nil {
				g.Log().Warningf(ctx, "移除在线会话失败: %v", removeErr)
			}
		}
	}

	return &v1.LogoutRes{}, nil
}

// GetAccessCodes 获取权限码
func (c *cAuth) GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res v1.GetAccessCodesRes, err error) {
	codes, err := service.Auth().GetAccessCodes(ctx)
	if err != nil {
		return nil, err
	}
	return v1.GetAccessCodesRes(codes), nil
}
