package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthStartReq struct {
	g.Meta     `path:"/member/oauth/start" method:"post" tags:"会员认证" summary:"发起会员第三方授权"`
	ProviderID int64  `json:"providerId" v:"required|min:1#member.auth_provider_required|member.auth_provider_required"`
	Purpose    string `json:"purpose" v:"required|in:login,bind,reauth#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Action     string `json:"action" v:"max-length:32#member_auth.invalid_auth_request"`
	Scene      string `json:"scene" v:"required|in:web,provider_qr,in_app#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Challenge  string `json:"challenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type AuthStartRes struct {
	EntryURL  string `json:"entryUrl"`
	FlowID    int64  `json:"flowId,string"`
	ExpiresIn int    `json:"expiresIn"`
}
