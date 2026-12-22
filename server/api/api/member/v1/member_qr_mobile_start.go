package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRMobileStartReq struct {
	g.Meta    `path:"/member/qr/mobile/start" method:"post" tags:"会员认证" summary:"扫码手机发起独立网页授权"`
	Ticket    string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Challenge string `json:"challenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type QRMobileStartRes = AuthStartRes
