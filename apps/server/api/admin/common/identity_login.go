package common

import (
	"github.com/gogf/gf/v2/frame/g"
)

type IdentityProvidersReq struct {
	g.Meta `path:"/identity/providers" method:"get" tags:"企业登录" summary:"当前租户可用身份源"`
}
type IdentityProvidersRes []IdentityPublicProvider
type IdentityAuthorizeReq struct {
	g.Meta `path:"/identity/authorize" method:"post" tags:"企业登录" summary:"开始企业授权登录"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityAuthorizeRes struct {
	Url string `json:"url"`
}
type IdentityCallbackReq struct {
	g.Meta `path:"/identity/callback" method:"post" tags:"企业登录" summary:"消费一次性授权回调"`
	Code   string `json:"code" v:"required|length:1,4096"`
	State  string `json:"state" v:"required|length:64,64"`
}
type IdentityCallbackRes LoginRes
type IdentityPasswordReq struct {
	g.Meta   `path:"/identity/password" method:"post" tags:"企业登录" summary:"LDAP/AD 登录"`
	Id       int64  `json:"id" v:"required|min:1"`
	Username string `json:"username" v:"required|length:1,128"`
	Password string `json:"password" v:"required|length:1,1024"`
}
type IdentityPasswordRes LoginRes

type IdentityPublicProvider struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// The ACS accepts a cross-site signed form. Only the browser-bound callback can issue a session.
type IdentitySAMLACSReq struct {
	g.Meta       `path:"/identity/saml/acs" method:"post" mime:"application/x-www-form-urlencoded" tags:"企业登录" summary:"接收 SAML 2.0 签名响应并返回本站"`
	SAMLResponse string `json:"SAMLResponse" v:"required|length:1,393216"`
	RelayState   string `json:"RelayState" v:"required|length:64,64"`
}
type IdentitySAMLACSRes struct{}
