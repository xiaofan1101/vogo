package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PayReq 后台确认订单收款请求：核实款项到账后登记收款凭证，订单按已支付开通。
// 凭证号（如银行流水号、转账单号）作为该渠道的交易号保存在支付流水中，同一渠道的凭证号不能重复登记。
type PayReq struct {
	g.Meta    `path:"/order/pay" method:"post" tags:"商业化" summary:"登记收款凭证并确认订单收款"`
	OrderId   string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Provider  string `json:"provider" v:"max-length:32#commerce.provider_too_long" d:"offline"`
	VoucherNo string `json:"voucherNo" v:"required|max-length:128#commerce.voucher_no_required|commerce.voucher_no_too_long" dc:"收款凭证号，如银行流水号、转账单号；去首尾空格后 1-128 个字符"`
	Remark    string `json:"remark" v:"max-length:500#commerce.payment_remark_too_long" dc:"收款备注，可选"`
}

// PayRes 订单支付响应
type PayRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}
