package v1

// Item 操作日志项
type Item struct {
	Id           int64    `json:"id,string"`
	Title        string   `json:"title"`
	Method       string   `json:"method"`
	Url          string   `json:"url"`
	Ip           string   `json:"ip"`
	UserAgent    string   `json:"userAgent"`
	RequestBody  string   `json:"requestBody"`
	ResponseBody string   `json:"responseBody"`
	ChangeDetail string   `json:"changeDetail" dc:"变更列表（JSON）：请求成功时业务交来的对象类型、编号、动作和改前改后；没有时为空"`
	TargetType   string   `json:"targetType" dc:"操作对象类型，按查看人的语言显示；没有时为空"`
	TargetIds    []string `json:"targetIds" dc:"操作对象编号"`
	TraceId      string   `json:"traceId" dc:"请求的链路编号"`
	Status       int      `json:"status"`
	Duration     int      `json:"duration"`
	UserId       int64    `json:"userId,string"`
	Username     string   `json:"username"`
	CreatedAt    string   `json:"createdAt"`
}

// ModuleItem 操作日志的一个模块：编码和按查看人语言显示的名称。
type ModuleItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// TenantActivityItem 对租户做过的一次操作：操作对象类型和动作编码、操作人、时间。
type TenantActivityItem struct {
	Id         int64  `json:"id,string"`
	TargetType string `json:"targetType"`
	Action     string `json:"action"`
	Username   string `json:"username"`
	CreatedAt  string `json:"createdAt"`
}
