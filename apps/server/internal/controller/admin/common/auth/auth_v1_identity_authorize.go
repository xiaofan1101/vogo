package auth

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/auth/v1"
)

func (c *ControllerV1) IdentityAuthorize(ctx context.Context, in *v1.IdentityAuthorizeReq) (*v1.IdentityAuthorizeRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateIdentityRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	location, browser, err := c.identitySourceSvc.Authorize(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	r.Cookie.SetHttpCookie(&http.Cookie{Name: identityBrowserCookie, Value: browser, Path: "/api/v1/admin/auth/identity", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	return &v1.IdentityAuthorizeRes{Url: location}, nil
}
