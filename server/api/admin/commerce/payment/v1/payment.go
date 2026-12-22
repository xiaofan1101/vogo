package v1

// Item 支付流水列表项。后台手工确认的收款，providerTradeNo 是登记的收款凭证号，
// remark、confirmedByName、confirmedAt 是登记时的备注、确认人用户名快照和确认时间；渠道回调到账的流水这三项为空。
type Item struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	OrderId  string `json:"orderId"`
	OrderNo  string `json:"orderNo"`
	Provider string `json:"provider"`
	// ProviderTypeName 是支付渠道的类型名，按请求语言翻译。
	ProviderTypeName string `json:"providerTypeName"`
	ProviderTradeNo  string `json:"providerTradeNo"`
	AmountCents      int64  `json:"amountCents"`
	Status           string `json:"status"`
	PaidAt           string `json:"paidAt"`
	CreatedAt        string `json:"createdAt"`
	Remark           string `json:"remark"`
	ConfirmedByName  string `json:"confirmedByName"`
	ConfirmedAt      string `json:"confirmedAt"`
}
