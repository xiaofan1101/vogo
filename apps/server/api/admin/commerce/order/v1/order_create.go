package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CreateReq 创建订单请求
type CreateReq struct {
	g.Meta          `path:"/order/create" method:"post" tags:"商业化" summary:"创建租户续费订单"`
	TenantId        string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	PackageId       string `json:"packageId" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
	Months          int    `json:"months" v:"required|min:1|max:120#commerce.months_required|commerce.months_too_small|commerce.months_too_large"`
	UnitAmountCents int64  `json:"unitAmountCents" v:"min:0#commerce.unit_amount_negative"`
	Currency        string `json:"currency" v:"max-length:8#commerce.currency_too_long" d:"CNY"`
	Subject         string `json:"subject" v:"max-length:200#commerce.subject_too_long"`
}

// CreateRes 创建订单响应
type CreateRes struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
}
