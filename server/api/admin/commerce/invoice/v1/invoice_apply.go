package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ApplyReq 发票申请请求
type ApplyReq struct {
	g.Meta  `path:"/invoice/apply" method:"post" tags:"商业化" summary:"申请订单发票"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Title   string `json:"title" v:"required|max-length:200#commerce.invoice_title_required|commerce.invoice_title_too_long"`
	TaxNo   string `json:"taxNo" v:"max-length:64#commerce.tax_no_too_long"`
	Remark  string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// ApplyRes 发票申请响应
type ApplyRes struct {
	Id string `json:"id"`
}
