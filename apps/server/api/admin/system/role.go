package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// RoleListReq 角色列表请求
type RoleListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Code        string `json:"code" v:"max-length:200"`
	DataScope   int    `json:"dataScope" v:"in:0,1,2,3,4"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"角色管理" summary:"获取角色列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Name        string `json:"name" v:"max-length:64#角色名称不能超过64个字符"`
	Status      int    `json:"status"`
}

// RoleListRes 角色列表响应
type RoleListRes struct {
	Items []RoleItem `json:"items"`
	Total int        `json:"total"`
}

// RoleItem 角色项
type RoleItem struct {
	AuditInfo
	Id               int64       `json:"id,string"`
	Name             string      `json:"name"`
	Code             string      `json:"code"`
	IsBuiltin        bool        `json:"isBuiltin"`
	DataScope        int         `json:"dataScope"`
	DeptIds          []string    `json:"deptIds"`
	FieldPermissions []string    `json:"fieldPermissions"`
	APIPermissions   []string    `json:"apiPermissions"`
	ValidFrom        *gtime.Time `json:"validFrom"`
	ValidUntil       *gtime.Time `json:"validUntil"`
	Status           int         `json:"status"`
	Sort             int         `json:"sort"`
	Remark           string      `json:"remark"`
}

// RoleProfile 角色资料与四类权限，只通过权限工作区原子保存。
type RoleProfile struct {
	Version          string      `json:"version" v:"max-length:64"`
	CatalogVersion   string      `json:"catalogVersion" v:"max-length:64"`
	Id               int64       `json:"id"`
	Name             string      `json:"name" v:"required|max-length:64#角色名称不能为空|角色名称不能超过64个字符"`
	Code             string      `json:"code" v:"required|max-length:64#角色编码不能为空|角色编码不能超过64个字符"`
	DataScope        int         `json:"dataScope" d:"3" v:"in:1,2,3,4#数据范围无效"`
	DeptIds          []int64     `json:"deptIds" v:"max-length:1000#自定义部门最多选择1000个，请改选上级部门"`
	FieldPermissions []string    `json:"fieldPermissions" v:"max-length:4000|foreach|max-length:128#字段权限最多4000项，每项不能超过128个字符"`
	APIPermissions   []string    `json:"apiPermissions" v:"max-length:100|foreach|max-length:64#开放 API 权限最多100项，每项不能超过64个字符"`
	ValidFrom        *gtime.Time `json:"validFrom"`
	ValidUntil       *gtime.Time `json:"validUntil"`
	Status           int         `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort             int         `json:"sort" d:"0"`
	Remark           string      `json:"remark" v:"max-length:500#备注不能超过500个字符"`
	MenuIds          []int64     `json:"menuIds" v:"max-length:2000#菜单权限最多选择2000个"`
}

// RoleDeleteReq 角色删除请求
type RoleDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"角色管理" summary:"删除角色"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的角色|单次批量操作最多支持 100 项"`
}

// RoleDeleteRes 角色删除响应
type RoleDeleteRes struct{}

// RoleStatusReq 角色状态修改请求
type RoleStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"角色管理" summary:"修改角色状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择角色|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// RoleStatusRes 角色状态修改响应
type RoleStatusRes struct{}

// RoleMembersAddReq 把用户加入角色
type RoleMembersAddReq struct {
	g.Meta  `path:"/members/add" method:"post" tags:"角色管理" summary:"把用户加入角色"`
	RoleId  int64   `json:"roleId" v:"required#请选择角色"`
	UserIds []int64 `json:"userIds" v:"required|max-length:100#请选择用户|单次批量操作最多支持 100 项"`
}

// RoleMembersAddRes 把用户加入角色响应
type RoleMembersAddRes struct{}

// RoleMembersRemoveReq 把用户移出角色
type RoleMembersRemoveReq struct {
	g.Meta  `path:"/members/remove" method:"post" tags:"角色管理" summary:"把用户移出角色"`
	RoleId  int64   `json:"roleId" v:"required#请选择角色"`
	UserIds []int64 `json:"userIds" v:"required|max-length:100#请选择用户|单次批量操作最多支持 100 项"`
}

// RoleMembersRemoveRes 把用户移出角色响应
type RoleMembersRemoveRes struct{}
