package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type QRRegisterReq struct {
	g.Meta `path:"/member/qr/register/confirm" method:"post" tags:"会员认证" summary:"目标电脑确认首次扫码注册"`
	QRCompleteBody
}

type QRRegisterRes = AuthCompleteRes
