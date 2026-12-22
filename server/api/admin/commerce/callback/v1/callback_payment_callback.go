package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PaymentCallbackReq 支付渠道回调请求
type PaymentCallbackReq struct {
	g.Meta          `path:"/callback" method:"post" tags:"商业化" summary:"支付渠道回调"`
	Provider        string `json:"provider" v:"required|max-length:32#commerce.provider_required|commerce.provider_too_long"`
	OrderId         string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	ProviderTradeNo string `json:"providerTradeNo" v:"required|max-length:128#commerce.provider_trade_no_required|commerce.provider_trade_no_too_long"`
	AmountCents     int64  `json:"amountCents" v:"min:0#commerce.payment_amount_negative"`
	Timestamp       string `json:"timestamp" v:"required|max-length:40#commerce.callback_timestamp_required|commerce.callback_timestamp_invalid"`
	Nonce           string `json:"nonce" v:"required|max-length:64#commerce.nonce_required|commerce.nonce_too_long"`
	Signature       string `json:"signature" v:"required|max-length:64#commerce.signature_required|commerce.signature_too_long"`
}

// PaymentCallbackRes 支付渠道回调响应
type PaymentCallbackRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}
