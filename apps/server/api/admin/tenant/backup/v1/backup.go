package v1

// Item 租户备份列表项
type Item struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	// TenantName 是租户名称，已删除的租户也带出来；页面不用再拉租户列表来对名称。
	TenantName string `json:"tenantName"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	Driver     string `json:"driver"`
	// FileName 只是备份文件名；服务器路径和对象存储地址不返回，下载经下载接口校验权限后进行。
	FileName      string `json:"fileName"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	Remark        string `json:"remark"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedAt     string `json:"createdAt"`
	Attempts      int    `json:"attempts"`
	StartedAt     string `json:"startedAt"`
	FinishedAt    string `json:"finishedAt"`
	NextAttemptAt string `json:"nextAttemptAt"`
	// Restorable 为 false 时这份备份只能下载：租户的数据已清除、正在清除，或者租户号重新开通过、备份是之前那个租户的。
	Restorable bool `json:"restorable"`
}
