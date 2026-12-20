package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// AlipayCallbackReq 支付宝官方异步通知请求
type AlipayCallbackReq struct {
	g.Meta `path:"/alipay/callback" method:"post" tags:"商业化" summary:"支付宝官方异步通知"`
}

type AlipayCallbackRes = PaymentCallbackRes
