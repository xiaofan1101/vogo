package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRApproveReq struct {
	Verifier string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	g.Meta   `path:"/member/qr/approve" method:"post" tags:"会员认证" summary:"手机明确批准电脑登录"`
	Ticket   string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Confirm  bool   `json:"confirm"`
}

type QRApproveRes = QRRes
