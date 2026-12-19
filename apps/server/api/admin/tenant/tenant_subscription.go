package tenant

import "github.com/gogf/gf/v2/frame/g"

// 「我的套餐」：普通租户查看本租户的套餐、到期、配额和订单，申请续费、取消自己待支付的续费申请。
// 租户一律取登录凭证，不接受参数指定；平台租户调用时返回明确错误。

// SubscriptionOverviewReq 我的套餐概要请求
type SubscriptionOverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"我的套餐" summary:"查看本租户的套餐、到期和配额"`
}

// SubscriptionOverviewRes 我的套餐概要响应
type SubscriptionOverviewRes struct {
	TenantId          string               `json:"tenantId"`
	TenantName        string               `json:"tenantName"`
	PackageId         string               `json:"packageId"`
	PackageName       string               `json:"packageName"`
	MonthlyPriceCents int64                `json:"monthlyPriceCents"`
	Currency          string               `json:"currency"`
	Modules           []SubscriptionModule `json:"modules"`
	Status            int                  `json:"status" dc:"租户状态：1 正常 2 停用 3 已过期 4 宽限期"`
	Lifecycle         string               `json:"lifecycle" dc:"active 正常、expiring 即将到期（7 天内）、expired 已过期、grace 宽限期、disabled 已停用"`
	ReadOnly          bool                 `json:"readOnly" dc:"已过期和宽限期只读，只能查看和申请续费"`
	ExpireAt          string               `json:"expireAt" dc:"到期时间（UTC，RFC3339），空表示长期有效"`
	RemainingDays     *int                 `json:"remainingDays" dc:"剩余天数，向上取整；长期有效时为 null，已过期为 0"`
	GraceDays         int                  `json:"graceDays"`
	GraceEndsAt       string               `json:"graceEndsAt" dc:"宽限期结束时间，只在宽限期返回"`
	Quotas            []SubscriptionQuota  `json:"quotas"`
	RenewalOptions    []RenewalOption      `json:"renewalOptions" dc:"可选续费时长和服务端计算的金额；没有套餐时为空"`
	PendingRenewal    *PendingRenewal      `json:"pendingRenewal" dc:"待支付的续费申请，没有时为 null"`
	OfflinePayment    string               `json:"offlinePaymentInstruction" dc:"平台填写的线下收款说明（纯文本）"`
}

// SubscriptionModule 套餐包含的功能模块（一级菜单）
type SubscriptionModule struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// SubscriptionQuota 配额用量与上限；limit 为 0 表示不限制
type SubscriptionQuota struct {
	Key          string `json:"key" dc:"max_users 用户数、max_storage 存储 MB、rate_limit_scale 后台限流倍率"`
	Limit        int64  `json:"limit"`
	CurrentUsage int64  `json:"currentUsage"`
	Percent      int    `json:"percent"`
	WarnLevel    string `json:"warnLevel"`
}

// RenewalOption 续费时长与金额
type RenewalOption struct {
	Months      int   `json:"months"`
	AmountCents int64 `json:"amountCents"`
}

// PendingRenewal 待支付的续费申请
type PendingRenewal struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	CreatedAt   string `json:"createdAt"`
}

// SubscriptionOrderListReq 本租户订单列表请求
type SubscriptionOrderListReq struct {
	g.Meta        `path:"/order/list" method:"get" tags:"我的套餐" summary:"查看本租户的订单"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status        int    `json:"status" v:"in:0,1,2,3#commerce.order_status_invalid" dc:"0 全部、1 待支付、2 已支付、3 已关闭"`
}

// SubscriptionOrderListRes 本租户订单列表响应
type SubscriptionOrderListRes struct {
	Items []SubscriptionOrderItem `json:"items"`
	Total int                     `json:"total"`
}

// SubscriptionOrderItem 本租户订单
type SubscriptionOrderItem struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	OrderType   string `json:"orderType" dc:"platform 平台建单、renewal 续费申请"`
	PackageName string `json:"packageName"`
	Subject     string `json:"subject"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	Status      int    `json:"status" dc:"1 待支付、2 已支付、3 已关闭"`
	PayMethod   string `json:"payMethod"`
	// PayMethodTypeName 是支付渠道的类型名，按请求语言翻译；未支付的订单为空。
	PayMethodTypeName string `json:"payMethodTypeName"`
	PaidAt            string `json:"paidAt"`
	CreatedAt         string `json:"createdAt"`
}

// SubscriptionRenewReq 申请续费请求：只传时长，金额由服务端按套餐单月价格计算
type SubscriptionRenewReq struct {
	g.Meta `path:"/renew" method:"post" tags:"我的套餐" summary:"申请续费（创建待支付的线下收款订单）"`
	Months int `json:"months" v:"required|in:1,3,6,12#commerce.renewal_months_required|commerce.renewal_months_invalid"`
}

// SubscriptionRenewRes 申请续费响应
type SubscriptionRenewRes struct {
	OrderId     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
	Months      int    `json:"months"`
}

// SubscriptionOrderCancelReq 取消续费申请请求：只能取消本租户待支付的续费订单。
// 与平台关单相同，官方支付渠道上可能已有交易时先关闭渠道交易，所以由服务自己管理事务。
type SubscriptionOrderCancelReq struct {
	g.Meta  `path:"/order/cancel" method:"post" tags:"我的套餐" summary:"取消待支付的续费申请" transaction:"service"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
}

// SubscriptionOrderCancelRes 取消续费申请响应：status 为 3 表示已关闭，为 2 表示渠道已付款、已按付款确认
type SubscriptionOrderCancelRes struct {
	OrderId string `json:"orderId"`
	Status  int    `json:"status"`
}
