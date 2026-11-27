package agentmanager

import "github.com/gogf/gf/v2/frame/g"

type PageReq struct {
	Page     int `json:"page" d:"1" v:"min:1"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:200"`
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

type RuntimeEnvironmentListReq struct {
	g.Meta `path:"/environments" method:"get" tags:"Agent 管理" summary:"运行环境列表"`
	PageReq
	Keyword string `json:"keyword" v:"max-length:100#搜索关键字不能超过100个字符"`
	Status  string `json:"status" v:"in:disabled,enabled"`
}

type RuntimeEnvironmentListRes struct {
	Items []RuntimeEnvironmentItem `json:"items"`
	Total int                      `json:"total"`
}

type RuntimeEnvironmentOption struct {
	Id        int64  `json:"id,string"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

type RuntimeEnvironmentOptionsReq struct {
	g.Meta `path:"/environments/options" method:"get" tags:"Agent 管理" summary:"可用运行环境选项"`
}

type RuntimeEnvironmentOptionsRes struct {
	Items []RuntimeEnvironmentOption `json:"items"`
}

type RuntimeEnvironmentSaveReq struct {
	g.Meta      `path:"/environments/save" method:"post" tags:"Agent 管理" summary:"保存运行环境"`
	Id          int64  `json:"id,string"`
	Code        string `json:"code" v:"required|max-length:64|regex:^[a-z0-9][a-z0-9_-]{0,63}$#环境编码不能为空|环境编码不能超过64个字符|环境编码只能包含小写字母、数字、下划线和短横线"`
	Name        string `json:"name" v:"required|length:1,128#环境名称不能为空|环境名称不能超过128个字符"`
	Description string `json:"description" v:"length:0,2000#环境描述不能超过2000个字符"`
	Enabled     bool   `json:"enabled"`
}

type RuntimeEnvironmentSaveRes struct {
	Id int64 `json:"id,string"`
}

type RuntimeEnvironmentStatusReq struct {
	g.Meta  `path:"/environments/status" method:"post" tags:"Agent 管理" summary:"启停运行环境"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#请选择运行环境|单次批量操作最多支持100项"`
	Enabled bool    `json:"enabled"`
}
type RuntimeEnvironmentStatusRes struct{}

type RuntimeEnvironmentDeleteReq struct {
	g.Meta `path:"/environments/delete" method:"post" tags:"Agent 管理" summary:"删除运行环境"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择运行环境|单次批量操作最多支持100项"`
}
type RuntimeEnvironmentDeleteRes struct{}

type PlatformTenantOption struct {
	Id     string `json:"id"`
	Name   string `json:"name"`
	Status int    `json:"status"`
}

type PlatformTenantOptionsReq struct {
	g.Meta `path:"/tenants/options" method:"get" tags:"Agent 管理" summary:"平台运行环境租户选项"`
}

type PlatformTenantOptionsRes struct {
	Items []PlatformTenantOption `json:"items"`
}

type PlatformRuntimeEnvironmentListReq struct {
	g.Meta   `path:"/environments" method:"get" tags:"Agent 管理" summary:"平台运行环境列表"`
	TenantId string `json:"tenantId" v:"required|max-length:32#请选择租户|租户 ID 不能超过32个字符"`
	PageReq
	Keyword string `json:"keyword" v:"max-length:100#搜索关键字不能超过100个字符"`
	Status  string `json:"status" v:"in:disabled,enabled"`
}

type PlatformRuntimeEnvironmentListRes struct {
	Items []RuntimeEnvironmentItem `json:"items"`
	Total int                      `json:"total"`
}

type PlatformRuntimeEnvironmentSaveReq struct {
	g.Meta      `path:"/environments/save" method:"post" tags:"Agent 管理" summary:"平台保存运行环境"`
	TenantId    string `json:"tenantId" v:"required|max-length:32#请选择租户|租户 ID 不能超过32个字符"`
	Id          int64  `json:"id,string"`
	Code        string `json:"code" v:"required|max-length:64|regex:^[a-z0-9][a-z0-9_-]{0,63}$#环境编码不能为空|环境编码不能超过64个字符|环境编码只能包含小写字母、数字、下划线和短横线"`
	Name        string `json:"name" v:"required|length:1,128#环境名称不能为空|环境名称不能超过128个字符"`
	Description string `json:"description" v:"length:0,2000#环境描述不能超过2000个字符"`
	Enabled     bool   `json:"enabled"`
}

type PlatformRuntimeEnvironmentSaveRes struct {
	Id int64 `json:"id,string"`
}

type PlatformRuntimeEnvironmentStatusReq struct {
	g.Meta   `path:"/environments/status" method:"post" tags:"Agent 管理" summary:"平台启停运行环境"`
	TenantId string  `json:"tenantId" v:"required|max-length:32#请选择租户|租户 ID 不能超过32个字符"`
	Ids      []int64 `json:"ids" v:"required|max-length:100#请选择运行环境|单次批量操作最多支持100项"`
	Enabled  bool    `json:"enabled"`
}

type PlatformRuntimeEnvironmentStatusRes struct{}

type PlatformRuntimeEnvironmentDeleteReq struct {
	g.Meta   `path:"/environments/delete" method:"post" tags:"Agent 管理" summary:"平台删除运行环境"`
	TenantId string  `json:"tenantId" v:"required|max-length:32#请选择租户|租户 ID 不能超过32个字符"`
	Ids      []int64 `json:"ids" v:"required|max-length:100#请选择运行环境|单次批量操作最多支持100项"`
}

type PlatformRuntimeEnvironmentDeleteRes struct{}
