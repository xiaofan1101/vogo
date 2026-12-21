package auth

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/library/browsersession"
	"vogo/internal/library/requestorigin"
)

func (c *ControllerV1) IdentityCallback(ctx context.Context, in *v1.IdentityCallbackReq) (*v1.IdentityCallbackRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := validateIdentityRequestOrigin(ctx, r); err != nil {
		return nil, err
	}
	out, err := c.identitySourceSvc.Callback(ctx, in.State, in.Code, r.Cookie.Get(browsersession.Admin.CookieName(r.Request, "identity")).String())
	r.Cookie.SetHttpCookie(&http.Cookie{Name: browsersession.Admin.CookieName(r.Request, "identity"), Value: "", Path: "/", HttpOnly: true, Secure: !requestorigin.LocalHTTP(r.Request), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	if err != nil {
		return nil, err
	}
	result, err := mapLoginOutput(ctx, out)
	if err != nil {
		return nil, err
	}
	res := v1.IdentityCallbackRes(*result)
	return &res, nil
}
