package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// WechatPayCallbackReq 微信支付官方异步通知请求
type WechatPayCallbackReq struct {
	g.Meta `path:"/wechat-pay/callback" method:"post" tags:"商业化" summary:"微信支付官方异步通知"`
}

type WechatPayCallbackRes = PaymentCallbackRes
