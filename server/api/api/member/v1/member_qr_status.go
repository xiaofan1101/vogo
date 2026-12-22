package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRStatusReq struct {
	g.Meta `path:"/member/qr/status" method:"get" tags:"会员认证" summary:"电脑查询扫码状态"`
	ID     int64 `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type QRStatusRes = QRRes
