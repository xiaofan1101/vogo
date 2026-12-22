package v1

// Module 套餐包含的功能模块（一级菜单）
type Module struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// Quota 配额用量与上限；limit 为 0 表示不限制
type Quota struct {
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
