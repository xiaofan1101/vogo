package v1

// Item 订单列表项
type Item struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	TenantId    string `json:"tenantId"`
	TenantName  string `json:"tenantName"`
	PackageId   string `json:"packageId"`
	PackageName string `json:"packageName"`
	Subject     string `json:"subject"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	Status      int    `json:"status"`
	PayMethod   string `json:"payMethod"`
	// PayMethodTypeName 是支付渠道的类型名，按请求语言翻译；未支付的订单为空。
	PayMethodTypeName string `json:"payMethodTypeName"`
	// OrderType 是订单类型：platform 平台建单，renewal 租户在「我的套餐」申请的续费。
	OrderType string `json:"orderType"`
	PaidAt    string `json:"paidAt"`
	CreatedAt string `json:"createdAt"`
}

type BatchCloseItem struct {
	OrderId string `json:"orderId"`
	Status  int    `json:"status" dc:"3 已关闭，2 已付款，0 处理失败"`
	Reason  string `json:"reason" dc:"失败原因"`
}
