package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantProvisionListReq 创建中和创建失败的租户列表请求：不分页，按提交时间排。
type TenantProvisionListReq struct {
	g.Meta `path:"/provision/list" method:"get" tags:"租户管理" summary:"获取创建中和创建失败的租户"`
}

// TenantProvisionListRes 创建中和创建失败的租户列表响应
type TenantProvisionListRes struct {
	Items []TenantProvisionItem `json:"items"`
}

// TenantProvisionItem 一个创建中或创建失败的租户。State：pending 排队等待、running 正在创建、failed 创建失败；
// Error 是最近一次失败的原因（按请求语言），没有失败过时为空。
type TenantProvisionItem struct {
	Id        string `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
}

// TenantPurgedListReq 数据已清除的租户列表请求：这些租户只能导出备份，可以用原租户号重新开通。按删除时间（删除前归档完成的时间）倒序。
type TenantPurgedListReq struct {
	g.Meta   `path:"/purged/list" method:"get" tags:"租户管理" summary:"获取数据已清除的租户"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

// TenantPurgedListRes 数据已清除的租户列表响应
type TenantPurgedListRes struct {
	Items []TenantPurgedItem `json:"items"`
	Total int                `json:"total"`
}

// TenantPurgedItem 一个数据已清除的租户：租户号、名称和删除时间（删除前归档完成的时间）。
type TenantPurgedItem struct {
	Id         string `json:"id"`
	Name       string `json:"name"`
	ArchivedAt string `json:"archivedAt"`
}

// TenantProvisionRetryReq 重试创建失败的租户请求
type TenantProvisionRetryReq struct {
	g.Meta `path:"/provision/retry" method:"post" tags:"租户管理" summary:"重试创建失败的租户"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantProvisionRetryRes 重试创建失败的租户响应
type TenantProvisionRetryRes struct{}

// TenantProvisionCancelReq 取消创建租户请求：排队等待和创建失败的可以取消，正在创建的不能。
type TenantProvisionCancelReq struct {
	g.Meta `path:"/provision/cancel" method:"post" tags:"租户管理" summary:"取消创建租户"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantProvisionCancelRes 取消创建租户响应
type TenantProvisionCancelRes struct{}
