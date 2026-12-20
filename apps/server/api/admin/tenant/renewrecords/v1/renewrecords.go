package v1

// Item 续费记录项
type Item struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenantId"`
	Source       string `json:"source" dc:"platform 平台续费、order 续费订单付款"`
	OrderNo      string `json:"orderNo" dc:"付款续费的订单号，平台续费为空"`
	OldExpireAt  string `json:"oldExpireAt" dc:"续费前的到期时间，空表示原来长期有效"`
	NewExpireAt  string `json:"newExpireAt"`
	OperatorId   int64  `json:"operatorId,string"`
	OperatorName string `json:"operatorName" dc:"操作人显示名：姓名 (账号)，没有姓名时是账号；支付回调自动续费没有操作人"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
}
