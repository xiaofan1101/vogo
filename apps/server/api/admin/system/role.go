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
	Name        string `json:"name"`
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

// RoleEditReq 角色编辑请求（创建/更新）
type RoleEditReq struct {
	Version          string `json:"version" v:"max-length:64"`
	CatalogVersion   string `json:"catalogVersion" v:"max-length:64"`
	g.Meta           `path:"/edit" method:"post" tags:"角色管理" summary:"创建或更新角色"`
	Id               int64       `json:"id"`
	Name             string      `json:"name" v:"required#角色名称不能为空"`
	Code             string      `json:"code" v:"required#角色编码不能为空"`
	DataScope        int         `json:"dataScope" d:"3"`
	DeptIds          []int64     `json:"deptIds"`
	FieldPermissions []string    `json:"fieldPermissions"`
	APIPermissions   []string    `json:"apiPermissions"`
	ValidFrom        *gtime.Time `json:"validFrom"`
	ValidUntil       *gtime.Time `json:"validUntil"`
	Status           int         `json:"status" d:"1"`
	Sort             int         `json:"sort" d:"0"`
	Remark           string      `json:"remark"`
	MenuIds          []int64     `json:"menuIds"`
}

// RoleEditRes 角色编辑响应
type RoleEditRes struct{}

// RoleDeleteReq 角色删除请求
type RoleDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"角色管理" summary:"删除角色"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的角色"`
}

// RoleDeleteRes 角色删除响应
type RoleDeleteRes struct{}

// RoleStatusReq 角色状态修改请求
type RoleStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"角色管理" summary:"修改角色状态"`
	Ids    []int64 `json:"ids" v:"required#请选择角色"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// RoleStatusRes 角色状态修改响应
type RoleStatusRes struct{}

// RoleMenuIdsReq 获取角色菜单ID列表请求
type RoleMenuIdsReq struct {
	g.Meta `path:"/menu-ids" method:"get" tags:"角色管理" summary:"获取角色关联的菜单ID列表"`
	RoleId int64 `json:"roleId" v:"required#角色ID不能为空"`
}

// RoleMenuIdsRes 角色菜单ID列表响应
type RoleMenuIdsRes struct {
	MenuIds []string `json:"menuIds"`
}
