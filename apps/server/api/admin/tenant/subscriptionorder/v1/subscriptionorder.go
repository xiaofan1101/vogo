package v1

// Item 本租户订单
type Item struct {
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
