package system

import "github.com/gogf/gf/v2/frame/g"

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

type OpenAPIRegistrationItem struct {
	OpenAPIPermission
	// NameZh、NameEn 是登记的中英文名称原文（没有登记时是内置的默认名称），编辑时用；列表显示用按请求语言选好的 Name。
	NameZh    string `json:"nameZh"`
	NameEn    string `json:"nameEn"`
	Id        int64  `json:"id,string"`
	Status    int    `json:"status"`
	AuthMode  string `json:"authMode"`
	PublicKey string `json:"publicKey"`
	Remark    string `json:"remark"`
	OpenAPIScope
}

type OpenAPITokenItem struct {
	Id         int64  `json:"id,string"`
	Name       string `json:"name"`
	TokenKey   string `json:"tokenKey"`
	RoleId     int64  `json:"roleId,string"`
	RoleName   string `json:"roleName"`
	Status     int    `json:"status"`
	ExpiresAt  string `json:"expiresAt"`
	LastUsedAt string `json:"lastUsedAt"`
	CreatedAt  string `json:"createdAt"`
	Remark     string `json:"remark"`
	OpenAPIScope
}

type OpenAPIOption struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type OpenAPIListReq struct {
	g.Meta `path:"/apis" method:"get" tags:"API 管理" summary:"本租户接口注册及可注册代码目录"`
}
type OpenAPIListRes struct {
	Items []OpenAPIRegistrationItem `json:"items"`
}
type OpenAPISaveReq struct {
	g.Meta   `path:"/apis/save" method:"post" tags:"API 管理" summary:"注册、分组或调整开放接口发布状态"`
	Id       int64  `json:"id" v:"min:0#openapi.id_invalid"`
	Code     string `json:"code" v:"required|max-length:128#openapi.code_required|openapi.code_too_long"`
	Name     string `json:"name" v:"required|max-length:100#openapi.name_required|openapi.name_too_long"`
	NameEn   string `json:"nameEn" v:"max-length:150#openapi.name_en_too_long"`
	AuthMode string `json:"authMode" v:"required|in:token,public#openapi.auth_mode_required|openapi.auth_mode_invalid"`
	Status   int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
	OpenAPIScopeInput
}
type OpenAPIScopeInput struct {
	ConfigAppId         int64    `json:"configAppId" v:"min:0#openapi.config_app_invalid"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId" v:"min:0#openapi.config_environment_invalid"`
	NamespaceScopes     []string `json:"namespaceScopes" v:"max-length:100|foreach|length:0,128#openapi.namespace_scopes_too_many||openapi.namespace_scope_too_long"`
	JobId               int64    `json:"jobId" v:"min:0#openapi.job_id_invalid"`
}
type OpenAPISaveRes struct {
	Id int64 `json:"id,string"`
}
type OpenAPIDeleteReq struct {
	g.Meta `path:"/apis/delete" method:"post" tags:"API 管理" summary:"注销接口并撤销公开地址"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}
type OpenAPIDeleteRes struct{}
type OpenAPITokenListReq struct {
	g.Meta   `path:"/tokens" method:"get" tags:"API 管理" summary:"分页查询 API Token；不返回摘要或明文"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100#openapi.page_size_invalid"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}
type OpenAPITokenListRes struct {
	Items []OpenAPITokenItem `json:"items"`
	Total int                `json:"total"`
}
type OpenAPITokenSaveReq struct {
	g.Meta    `path:"/tokens/save" method:"post" tags:"API 管理" summary:"创建或修改统一 Token；创建时明文仅返回一次"`
	Id        int64  `json:"id" v:"min:0#openapi.id_invalid"`
	Name      string `json:"name" v:"required|max-length:100#openapi.token_name_required|openapi.token_name_too_long"`
	RoleId    int64  `json:"roleId" v:"required|min:1#openapi.role_required|openapi.role_required"`
	Status    int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	ExpiresAt string `json:"expiresAt" v:"max-length:40#openapi.expires_at_format"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
	OpenAPIScopeInput
}
type OpenAPITokenSaveRes struct {
	Id    int64  `json:"id,string"`
	Token string `json:"token,omitempty"`
}
type OpenAPITokenRotateReq struct {
	g.Meta `path:"/tokens/rotate" method:"post" tags:"API 管理" summary:"轮换 Token；旧凭证立即失效，新凭证仅返回一次"`
	Id     int64 `json:"id" v:"required|min:1#openapi.id_required|openapi.id_invalid"`
}
type OpenAPITokenRotateRes struct {
	Token string `json:"token"`
}
type OpenAPITokenDeleteReq struct {
	g.Meta `path:"/tokens/delete" method:"post" tags:"API 管理" summary:"撤销并删除 API Token"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}
type OpenAPITokenDeleteRes struct{}
type OpenAPIOptionsReq struct {
	g.Meta   `path:"/options" method:"get" tags:"API 管理" summary:"搜索本租户可绑定的角色和业务范围，每次最多 100 项"`
	Kind     string `json:"kind" v:"required|in:role,app,environment,namespace,job#openapi.option_kind_invalid|openapi.option_kind_invalid"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	ParentId int64  `json:"parentId" v:"min:0#openapi.parent_id_invalid"`
}
type OpenAPIOptionsRes struct {
	Items []OpenAPIOption `json:"items"`
}
