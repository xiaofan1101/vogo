package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRCompleteReq struct {
	g.Meta `path:"/member/qr/complete" method:"post" tags:"会员认证" summary:"原电脑一次性完成扫码登录"`
	QRCompleteBody
}

type QRCompleteRes = AuthCompleteRes
