package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RenewReq 申请续费请求：只传时长，金额由服务端按套餐单月价格计算
type RenewReq struct {
	g.Meta `path:"/renew" method:"post" tags:"我的套餐" summary:"申请续费（创建待支付的线下收款订单）"`
	Months int `json:"months" v:"required|in:1,3,6,12#commerce.renewal_months_required|commerce.renewal_months_invalid"`
}

// RenewRes 申请续费响应
type RenewRes struct {
	OrderId     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
	Months      int    `json:"months"`
}
