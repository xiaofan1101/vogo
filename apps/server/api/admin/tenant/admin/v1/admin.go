package v1

// Item 是一个可重置密码的租户用户。
type Item struct {
	UserId        int64  `json:"userId,string"`
	Username      string `json:"username"`
	RealName      string `json:"realName"`
	Status        int    `json:"status"`
	IsTenantAdmin bool   `json:"isTenantAdmin"`
}
