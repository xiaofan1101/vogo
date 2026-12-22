package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// The ACS accepts a cross-site signed form. Only the browser-bound callback can issue a session.
type IdentitySAMLACSReq struct {
	g.Meta       `path:"/identity/saml/acs" method:"post" mime:"application/x-www-form-urlencoded" tags:"企业登录" summary:"接收 SAML 2.0 签名响应并返回本站"`
	SAMLResponse string `json:"SAMLResponse" v:"required|length:1,393216#identity.saml_response_invalid|identity.saml_response_invalid"`
	RelayState   string `json:"RelayState" v:"required|length:64,64#identity.callback_invalid|identity.callback_invalid"`
}

type IdentitySAMLACSRes struct{}
