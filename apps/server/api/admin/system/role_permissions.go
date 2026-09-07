package system

import "github.com/gogf/gf/v2/frame/g"

type RoleWorkspaceReq struct {
	g.Meta `path:"/workspace" method:"get" tags:"角色管理" summary:"读取角色权限工作区和真实授权目录"`
	Id     int64 `json:"id" v:"min:0"`
}

type RoleWorkspaceRes struct {
	CanGrantAllData bool                      `json:"canGrantAllData"`
	Role            RoleItem                  `json:"role"`
	MenuIds         []string                  `json:"menuIds"`
	Version         string                    `json:"version"`
	CatalogVersion  string                    `json:"catalogVersion"`
	Menus           []RolePermissionMenu      `json:"menus"`
	Fields          []FieldPermissionResource `json:"fields"`
	APIs            []OpenAPIPermission       `json:"apis"`
	Departments     []RolePermissionDept      `json:"departments"`
}

type RolePermissionSaveReq struct {
	g.Meta `path:"/permissions" method:"post" tags:"角色管理" summary:"原子保存角色资料及四类权限，版本冲突返回 409"`
	RoleEditReq
}

type RolePermissionSaveRes struct{}

type OpenAPIPermission struct {
	ServiceName   string `json:"serviceName"`
	ServiceNameEn string `json:"serviceNameEn"`
	Registered    bool   `json:"registered"`
	Enabled       bool   `json:"enabled"`
	Code          string `json:"code"`
	Service       string `json:"service"`
	Name          string `json:"name"`
	NameEn        string `json:"nameEn"`
	Method        string `json:"method"`
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	Credential    string `json:"credential"`
}

type RolePermissionMenu struct {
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

type RolePermissionDept struct {
	Id         string `json:"id"`
	Pid        string `json:"pid"`
	Name       string `json:"name"`
	Assignable bool   `json:"assignable"`
}

type RoleScopePreviewReq struct {
	g.Meta    `path:"/scope-preview" method:"post" tags:"角色管理" summary:"预览角色数据范围与当前账号真实有效范围，不返回范围外记录"`
	UserId    int64   `json:"userId" v:"min:0"`
	DataScope int     `json:"dataScope" v:"required|in:1,2,3,4"`
	DeptIds   []int64 `json:"deptIds" v:"max-length:10000"`
}
type RoleScopePreviewRes struct {
	UserId          string   `json:"userId"`
	Account         string   `json:"account"`
	DeptId          string   `json:"deptId"`
	CurrentScope    int      `json:"currentScope"`
	CurrentDeptIds  []string `json:"currentDeptIds"`
	ProposedScope   int      `json:"proposedScope"`
	ProposedDeptIds []string `json:"proposedDeptIds"`
	SelfIncluded    bool     `json:"selfIncluded"`
}

type APIRoleOptionsReq struct {
	g.Meta `path:"/api-role-options" method:"get" tags:"角色管理" summary:"接入凭证可绑定的本租户有效角色"`
}
type APIRoleOption struct {
	Id             int64    `json:"id,string"`
	Name           string   `json:"name"`
	APIPermissions []string `json:"apiPermissions"`
}
type APIRoleOptionsRes struct {
	Items []APIRoleOption `json:"items"`
}
