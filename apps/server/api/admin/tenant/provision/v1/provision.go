package v1

// Item 一个创建中或创建失败的租户。State：pending 排队等待、running 正在创建、failed 创建失败；
// Error 是最近一次失败的原因（按请求语言），没有失败过时为空。
type Item struct {
	Id        string `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
}
