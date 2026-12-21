package v1

import (
	"github.com/gogf/gf/v2/os/gtime"

	systemapi "vogo/api/admin/system"
)

type FieldPermissionResource struct {
	Code        string                 `json:"code"`
	Name        string                 `json:"name"`
	Module      string                 `json:"module"`
	Permissions []string               `json:"permissions"`
	Fields      []FieldPermissionField `json:"fields"`
}

type FieldPermissionField struct {
	Sources []string `json:"sources"`

	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Sensitive    bool     `json:"sensitive"`
	DefaultMode  string   `json:"defaultMode"`
	Group        string   `json:"group"`
	AllowedModes []string `json:"allowedModes"`
	FixedReason  string   `json:"fixedReason"`
}

// Item 角色项
type Item struct {
	systemapi.AuditInfo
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

type PermissionMenu struct {
	Id         string `json:"id"`
	Pid        string `json:"pid"`
	Title      string `json:"title"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	AuthCode   string `json:"authCode"`
	Type       int    `json:"type"`
	Status     int    `json:"status"`
	Assignable bool   `json:"assignable"`
	Reason     string `json:"reason"`
	ReadOnly   bool   `json:"readOnly"`
}

// PermissionDept 是角色授权里可选的部门：Assignable 表示部门连同全部下级都在操作人范围内，可以授出。
type PermissionDept struct {
	Id          string `json:"id"`
	Pid         string `json:"pid"`
	Name        string `json:"name"`
	Assignable  bool   `json:"assignable"`
	HasChildren bool   `json:"hasChildren"`
	// TreePath 只在搜索和按编号查询时返回，列出操作人能看到的各级上级，从顶层到直接上级。
	TreePath []PermissionDeptPathNode `json:"treePath,omitempty"`
}

type PermissionDeptPathNode struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

type Fields struct {
	OperatorCode   string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	Version        string `json:"version" v:"max-length:64#role.version_invalid"`
	CatalogVersion string `json:"catalogVersion" v:"max-length:64#role.catalog_version_invalid"`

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
