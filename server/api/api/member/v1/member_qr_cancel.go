package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRCancelReq struct {
	g.Meta `path:"/member/qr/cancel" method:"post" tags:"会员认证" summary:"取消电脑扫码登录"`
	ID     int64 `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type QRCancelRes = QRRes
