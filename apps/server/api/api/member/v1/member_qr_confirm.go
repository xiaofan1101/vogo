package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRConfirmReq struct {
	g.Meta `path:"/member/qr/confirm" method:"get" tags:"会员认证" summary:"手机查看目标电脑并确认"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type QRConfirmRes = AuthEntryRes
