package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// RoleListReq 角色列表请求
type RoleListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Code          string `json:"code" v:"max-length:200#role.code_filter_too_long"`
	DataScope     int    `json:"dataScope" v:"in:0,1,2,3,4#role.data_scope_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"角色管理" summary:"获取角色列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:64#role.name_too_long"`
	Status        int    `json:"status"`
}

// RoleListRes 角色列表响应
type RoleListRes struct {
	Items []RoleItem `json:"items"`
	Total int        `json:"total"`
}

// RoleItem 角色项
type RoleItem struct {
	AuditInfo
	Id               int64    `json:"id,string"`
	Name             string   `json:"name"`
	Code             string   `json:"code"`
	IsBuiltin        bool     `json:"isBuiltin"`
	DataScope        int      `json:"dataScope"`
	DeptIds          []string `json:"deptIds"`
	FieldPermissions []string `json:"fieldPermissions"`
	APIPermissions   []string `json:"apiPermissions"`
	ValidFrom        string   `json:"validFrom" dc:"角色生效时间（UTC，RFC3339），空表示不限"`
	ValidUntil       string   `json:"validUntil" dc:"角色失效时间（UTC，RFC3339），空表示不限"`
	Status           int      `json:"status"`
	Sort             int      `json:"sort"`
	Remark           string   `json:"remark"`
}

// RoleProfile 角色资料与四类权限，只通过权限工作区原子保存。
type RoleProfile struct {
	Version          string      `json:"version" v:"max-length:64#role.version_invalid"`
	CatalogVersion   string      `json:"catalogVersion" v:"max-length:64#role.catalog_version_invalid"`
	Id               int64       `json:"id"`
	Name             string      `json:"name" v:"required|max-length:64#role.name_required|role.name_too_long"`
	Code             string      `json:"code" v:"required|max-length:64#role.code_required|role.code_too_long"`
	DataScope        int         `json:"dataScope" d:"3" v:"in:1,2,3,4#role.data_scope_invalid"`
	DeptIds          []int64     `json:"deptIds" v:"max-length:1000#role.custom_depts_too_many"`
	FieldPermissions []string    `json:"fieldPermissions" v:"max-length:4000|foreach|max-length:128#role.field_permissions_too_many||role.field_permissions_too_many"`
	APIPermissions   []string    `json:"apiPermissions" v:"max-length:100|foreach|max-length:64#role.api_permissions_too_many||role.api_permissions_too_many"`
	ValidFrom        *gtime.Time `json:"validFrom"`
	ValidUntil       *gtime.Time `json:"validUntil"`
	Status           int         `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort             *int        `json:"sort"`
	Remark           string      `json:"remark" v:"max-length:500#common.remark_too_long"`
	MenuIds          []int64     `json:"menuIds" v:"max-length:2000#role.menus_too_many"`
}

// RoleDeleteReq 角色删除请求
type RoleDeleteReq struct {
	g.Meta       `path:"/delete" method:"post" tags:"角色管理" summary:"删除角色"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#role.delete_ids_required|common.batch_limit"`
}

// RoleDeleteRes 角色删除响应
type RoleDeleteRes struct{}

// RoleStatusReq 角色状态修改请求
type RoleStatusReq struct {
	g.Meta       `path:"/status" method:"post" tags:"角色管理" summary:"修改角色状态"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Ids          []int64 `json:"ids" v:"required|max-length:100#role.role_required|common.batch_limit"`
	Status       int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// RoleStatusRes 角色状态修改响应
type RoleStatusRes struct{}

// RoleMembersAddReq 把用户加入角色
type RoleMembersAddReq struct {
	g.Meta  `path:"/members/add" method:"post" tags:"角色管理" summary:"把用户加入角色"`
	RoleId  int64   `json:"roleId" v:"required#role.role_required"`
	UserIds []int64 `json:"userIds" v:"required|max-length:100#role.users_required|common.batch_limit"`
}

// RoleMembersAddRes 把用户加入角色响应
type RoleMembersAddRes struct{}

// RoleMembersRemoveReq 把用户移出角色
type RoleMembersRemoveReq struct {
	g.Meta       `path:"/members/remove" method:"post" tags:"角色管理" summary:"把用户移出角色"`
	OperatorCode string  `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	RoleId       int64   `json:"roleId" v:"required#role.role_required"`
	UserIds      []int64 `json:"userIds" v:"required|max-length:100#role.users_required|common.batch_limit"`
}

// RoleMembersRemoveRes 把用户移出角色响应
type RoleMembersRemoveRes struct{}
