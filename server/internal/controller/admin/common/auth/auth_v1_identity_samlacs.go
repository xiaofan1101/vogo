package auth

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/common/auth/v1"
	"vogo/internal/library/i18n"
)

func (c *ControllerV1) IdentitySAMLACS(ctx context.Context, in *v1.IdentitySAMLACSReq) (*v1.IdentitySAMLACSRes, error) {
	target, err := c.identitySourceSvc.SAMLACS(ctx, in.RelayState, in.SAMLResponse)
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
