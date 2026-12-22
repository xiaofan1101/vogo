package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CreateReq 创建退款请求
type CreateReq struct {
	g.Meta      `path:"/refund/create" method:"post" tags:"商业化" summary:"创建订单退款" transaction:"service"`
	RequestId   string `json:"requestId" v:"required|max-length:32|regex:^[A-Za-z0-9_-]{16,32}$#commerce.refund_request_id_required|commerce.refund_request_id_invalid|commerce.refund_request_id_invalid"`
	OrderId     string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	AmountCents int64  `json:"amountCents" v:"required|min:1#commerce.refund_amount_required|commerce.refund_amount_not_positive"`
	Reason      string `json:"reason" v:"max-length:500#commerce.refund_reason_too_long"`
}

// CreateRes 创建退款响应
type CreateRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}
