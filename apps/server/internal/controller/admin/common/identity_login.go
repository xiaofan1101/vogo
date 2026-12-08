package common

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	api "vogo/api/admin/common"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	systemidentity "vogo/internal/service/system/identity"
)

const identityBrowserCookie = "vogo_identity_browser"

func (c *cAuth) IdentityProviders(ctx context.Context, in *api.IdentityProvidersReq) (*api.IdentityProvidersRes, error) {
	items, err := systemidentity.IdentitySource().Providers(ctx)
	out := api.IdentityProvidersRes{}
	for _, item := range items {
		out = append(out, api.IdentityPublicProvider{ID: item.ID, Name: item.Name, Kind: item.Kind})
	}
	return &out, err
}
func (c *cAuth) IdentityAuthorize(ctx context.Context, in *api.IdentityAuthorizeReq) (*api.IdentityAuthorizeRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateIdentityRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	location, browser, err := systemidentity.IdentitySource().Authorize(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	r.Cookie.SetHttpCookie(&http.Cookie{Name: identityBrowserCookie, Value: browser, Path: "/api/v1/admin/auth/identity", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	return &api.IdentityAuthorizeRes{Url: location}, nil
}
func identityLoginResponse(out *model.LoginOutput) api.LoginRes {
	return *mapLoginOutput(out)
}
func (c *cAuth) IdentityCallback(ctx context.Context, in *api.IdentityCallbackReq) (*api.IdentityCallbackRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateIdentityRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	out, err := systemidentity.IdentitySource().Callback(ctx, in.State, in.Code, r.Cookie.Get(identityBrowserCookie).String())
	r.Cookie.SetHttpCookie(&http.Cookie{Name: identityBrowserCookie, Value: "", Path: "/api/v1/admin/auth/identity", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	if err != nil {
		return nil, err
	}
	res := api.IdentityCallbackRes(identityLoginResponse(out))
	return &res, nil
}
func (c *cAuth) IdentityPassword(ctx context.Context, in *api.IdentityPasswordReq) (*api.IdentityPasswordRes, error) {
	if err := validateIdentityRequestOrigin(ctx, ghttp.RequestFromCtx(ctx)); err != nil {
		return nil, err
	}
	out, err := systemidentity.IdentitySource().PasswordLogin(ctx, in.Id, in.Username, in.Password)
	if err != nil {
		return nil, err
	}
	res := api.IdentityPasswordRes(identityLoginResponse(out))
	return &res, nil
}

func (c *cAuth) IdentitySAMLACS(ctx context.Context, in *api.IdentitySAMLACSReq) (*api.IdentitySAMLACSRes, error) {
	target, err := systemidentity.IdentitySource().SAMLACS(ctx, in.RelayState, in.SAMLResponse)
	if err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Header().Set("Location", target)
	// 浏览器直接跟随 Location 跳转，一般看不到正文；正文按请求语言写。
	r.Response.WriteStatus(http.StatusSeeOther, i18n.T(ctx, "identity.saml_redirecting", nil))
	return nil, nil
}
