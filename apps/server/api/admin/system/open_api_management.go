package system

import "github.com/gogf/gf/v2/frame/g"

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

type OpenAPIGroupItem struct {
	Id       int64  `json:"id,string"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	NameEn   string `json:"nameEn"`
	Status   int    `json:"status"`
	Sort     int    `json:"sort"`
	Remark   string `json:"remark"`
	APICount int    `json:"apiCount"`
}

type OpenAPIRegistrationItem struct {
	OpenAPIPermission
	Id          int64  `json:"id,string"`
	GroupId     int64  `json:"groupId,string"`
	GroupName   string `json:"groupName"`
	GroupStatus int    `json:"groupStatus"`
	Status      int    `json:"status"`
	AuthMode    string `json:"authMode"`
	PublicKey   string `json:"publicKey"`
	Remark      string `json:"remark"`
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
type OpenAPIGroupListReq struct {
	g.Meta `path:"/groups" method:"get" tags:"API 管理" summary:"本租户 API 分组"`
}
type OpenAPIGroupListRes struct {
	Items []OpenAPIGroupItem `json:"items"`
}
type OpenAPIGroupSaveReq struct {
	g.Meta `path:"/groups/save" method:"post" tags:"API 管理" summary:"新增或修改 API 分组"`
	Id     int64  `json:"id" v:"min:0"`
	Code   string `json:"code" v:"required|max-length:64"`
	Name   string `json:"name" v:"required|max-length:100"`
	NameEn string `json:"nameEn" v:"max-length:150"`
	Status int    `json:"status" v:"required|in:1,2"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark" v:"max-length:500"`
}
type OpenAPIGroupSaveRes struct {
	Id int64 `json:"id,string"`
}
type OpenAPIGroupDeleteReq struct {
	g.Meta `path:"/groups/delete" method:"post" tags:"API 管理" summary:"删除没有注册接口的分组"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type OpenAPIGroupDeleteRes struct{}
type OpenAPISaveReq struct {
	g.Meta   `path:"/apis/save" method:"post" tags:"API 管理" summary:"注册、分组或调整开放接口发布状态"`
	Id       int64  `json:"id" v:"min:0"`
	GroupId  int64  `json:"groupId" v:"required|min:1"`
	Code     string `json:"code" v:"required|max-length:128"`
	Name     string `json:"name" v:"required|max-length:100"`
	NameEn   string `json:"nameEn" v:"max-length:150"`
	AuthMode string `json:"authMode" v:"required|in:token,public"`
	Status   int    `json:"status" v:"required|in:1,2"`
	Remark   string `json:"remark" v:"max-length:500"`
	OpenAPIScopeInput
}
type OpenAPIScopeInput struct {
	ConfigAppId         int64    `json:"configAppId" v:"min:0"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId" v:"min:0"`
	NamespaceScopes     []string `json:"namespaceScopes" v:"max-length:100|foreach|length:0,128#命名空间范围最多100个||命名空间范围不能超过128个字符"`
	JobId               int64    `json:"jobId" v:"min:0"`
}
type OpenAPISaveRes struct {
	Id int64 `json:"id,string"`
}
type OpenAPIDeleteReq struct {
	g.Meta `path:"/apis/delete" method:"post" tags:"API 管理" summary:"注销接口并撤销公开地址"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type OpenAPIDeleteRes struct{}
type OpenAPITokenListReq struct {
	g.Meta   `path:"/tokens" method:"get" tags:"API 管理" summary:"分页查询 API Token；不返回摘要或明文"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100"`
	Keyword  string `json:"keyword" v:"max-length:100"`
}
type OpenAPITokenListRes struct {
	Items []OpenAPITokenItem `json:"items"`
	Total int                `json:"total"`
}
type OpenAPITokenSaveReq struct {
	g.Meta    `path:"/tokens/save" method:"post" tags:"API 管理" summary:"创建或修改统一 Token；创建时明文仅返回一次"`
	Id        int64  `json:"id" v:"min:0"`
	Name      string `json:"name" v:"required|max-length:100"`
	RoleId    int64  `json:"roleId" v:"required|min:1"`
	Status    int    `json:"status" v:"required|in:1,2"`
	ExpiresAt string `json:"expiresAt" v:"max-length:40"`
	Remark    string `json:"remark" v:"max-length:500"`
	OpenAPIScopeInput
}
type OpenAPITokenSaveRes struct {
	Id    int64  `json:"id,string"`
	Token string `json:"token,omitempty"`
}
type OpenAPITokenRotateReq struct {
	g.Meta `path:"/tokens/rotate" method:"post" tags:"API 管理" summary:"轮换 Token；旧凭证立即失效，新凭证仅返回一次"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type OpenAPITokenRotateRes struct {
	Token string `json:"token"`
}
type OpenAPITokenDeleteReq struct {
	g.Meta `path:"/tokens/delete" method:"post" tags:"API 管理" summary:"撤销并删除 API Token"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type OpenAPITokenDeleteRes struct{}
type OpenAPIOptionsReq struct {
	g.Meta   `path:"/options" method:"get" tags:"API 管理" summary:"搜索本租户可绑定的角色和业务范围，每次最多 100 项"`
	Kind     string `json:"kind" v:"required|in:role,app,environment,namespace,job"`
	Keyword  string `json:"keyword" v:"max-length:100"`
	ParentId int64  `json:"parentId" v:"min:0"`
}
type OpenAPIOptionsRes struct {
	Items []OpenAPIOption `json:"items"`
}
