package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRScanReq struct {
	g.Meta `path:"/member/qr/scan" method:"get" tags:"会员认证" summary:"手机扫码入口"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type QRScanRes = AuthEntryRes
