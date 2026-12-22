package v1

// Item 退款列表项
type Item struct {
	Id          string `json:"id"`
	TenantId    string `json:"tenantId"`
	OrderId     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	RefundedAt  string `json:"refundedAt"`
	CreatedAt   string `json:"createdAt"`
	Provider    string `json:"provider"`
	// ProviderTypeName 是原支付渠道的类型名，按请求语言翻译。
	ProviderTypeName string `json:"providerTypeName"`
	ProviderRefundNo string `json:"providerRefundNo"`
	// LastErrorCode 是最近一次查询渠道结果失败的分类编码，LastError 是按请求语言翻译的说明。
	LastErrorCode string `json:"lastErrorCode"`
	LastError     string `json:"lastError"`
}
