package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRStartReq struct {
	g.Meta              `path:"/member/qr/start" method:"post" tags:"会员认证" summary:"创建电脑扫码登录"`
	ProviderID          int64  `json:"providerId" v:"required|min:1#member.auth_provider_required|member.auth_provider_required"`
	PollChallenge       string `json:"pollChallenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	CompletionChallenge string `json:"completionChallenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	DeviceHint          string `json:"deviceHint" v:"max-length:200#member_auth.invalid_auth_request"`
}

type QRStartRes = QRRes
