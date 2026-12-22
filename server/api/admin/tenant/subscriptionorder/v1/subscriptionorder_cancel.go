package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CancelReq 取消续费申请请求：只能取消本租户待支付的续费订单。
// 与平台关单相同，官方支付渠道上可能已有交易时先关闭渠道交易，所以由服务自己管理事务。
type CancelReq struct {
	g.Meta  `path:"/order/cancel" method:"post" tags:"我的套餐" summary:"取消待支付的续费申请" transaction:"service"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
}

// CancelRes 取消续费申请响应：status 为 3 表示已关闭，为 2 表示渠道已付款、已按付款确认
type CancelRes struct {
	OrderId string `json:"orderId"`
	Status  int    `json:"status"`
}
