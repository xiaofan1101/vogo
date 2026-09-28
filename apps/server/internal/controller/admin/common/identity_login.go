package common

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	api "vogo/api/admin/common"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

const identityBrowserCookie = "vogo_identity_browser"

func (c *cAuth) IdentityProviders(ctx context.Context, in *api.IdentityProvidersReq) (*api.IdentityProvidersRes, error) {
	items, err := systemservice.IdentitySource().Providers(ctx)
	out := api.IdentityProvidersRes{}
	for _, item := range items {
		out = append(out, api.IdentityPublicProvider{ID: item.ID, Name: item.Name, Kind: item.Kind})
	}
	return &out, err
}
func (c *cAuth) IdentityAuthorize(ctx context.Context, in *api.IdentityAuthorizeReq) (*api.IdentityAuthorizeRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateRefreshRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	location, browser, err := systemservice.IdentitySource().Authorize(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	r.Cookie.SetHttpCookie(&http.Cookie{Name: identityBrowserCookie, Value: browser, Path: "/api/v1/admin/auth/identity", HttpOnly: true, Secure: newRefreshTokenCookie("", 0).Secure, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	return &api.IdentityAuthorizeRes{Url: location}, nil
}
func identityLoginResponse(ctx context.Context, out *model.LoginOutput) api.LoginRes {
	ghttp.RequestFromCtx(ctx).Cookie.SetHttpCookie(newRefreshTokenCookie(out.RefreshToken, out.RefreshMaxAge))
	return api.LoginRes{UserId: out.UserID, TenantId: out.TenantID, Username: out.Username, RealName: out.RealName, Avatar: out.Avatar, Roles: out.Roles, AccessToken: out.AccessToken, MustChangePassword: out.MustChangePassword, SessionId: out.SessionID}
}
func (c *cAuth) IdentityCallback(ctx context.Context, in *api.IdentityCallbackReq) (*api.IdentityCallbackRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateRefreshRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	out, err := systemservice.IdentitySource().Callback(ctx, in.State, in.Code, r.Cookie.Get(identityBrowserCookie).String())
	r.Cookie.SetHttpCookie(&http.Cookie{Name: identityBrowserCookie, Value: "", Path: "/api/v1/admin/auth/identity", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	if err != nil {
		return nil, err
	}
	res := api.IdentityCallbackRes(identityLoginResponse(ctx, out))
	return &res, nil
}
func (c *cAuth) IdentityPassword(ctx context.Context, in *api.IdentityPasswordReq) (*api.IdentityPasswordRes, error) {
	if err := validateRefreshRequestOrigin(ctx, ghttp.RequestFromCtx(ctx)); err != nil {
		return nil, err
	}
	out, err := systemservice.IdentitySource().PasswordLogin(ctx, in.Id, in.Username, in.Password)
	if err != nil {
		return nil, err
	}
	res := api.IdentityPasswordRes(identityLoginResponse(ctx, out))
	return &res, nil
}

func (c *cAuth) IdentitySAMLACS(ctx context.Context, in *api.IdentitySAMLACSReq) (*api.IdentitySAMLACSRes, error) {
	target, err := systemservice.IdentitySource().SAMLACS(ctx, in.RelayState, in.SAMLResponse)
	if err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Header().Set("Location", target)
	r.Response.WriteStatus(http.StatusSeeOther, "正在返回登录页面")
	return nil, nil
}
