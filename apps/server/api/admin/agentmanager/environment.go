package agentmanager

type PageParams struct {
	Page     int `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
}

type RuntimeEnvironmentItem struct {
	AuditInfo
	Id          int64  `json:"id,string"`
	TenantId    string `json:"tenantId"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsDefault   bool   `json:"isDefault"`
	Status      string `json:"status"`
	NodeCount   int    `json:"nodeCount"`
	OnlineCount int    `json:"onlineCount"`
}
