package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CloseReq 关闭待支付订单请求。官方渠道先关闭渠道交易并查单确认；渠道已付款时按付款确认履约。
type CloseReq struct {
	g.Meta  `path:"/order/close" method:"post" tags:"商业化" summary:"关闭待支付订单" transaction:"service"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
}

// CloseRes 关闭订单响应：status 为 3 表示已关闭，为 2 表示渠道已付款、已按付款确认。
type CloseRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}
