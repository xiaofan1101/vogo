package system

import "github.com/gogf/gf/v2/frame/g"

type RoleWorkspaceReq struct {
	g.Meta `path:"/workspace" method:"get" tags:"角色管理" summary:"读取角色权限工作区和真实授权目录"`
	Id     int64 `json:"id" v:"min:0#role_permission.id_invalid"`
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
	g.Meta       `path:"/permissions" method:"post" tags:"角色管理" summary:"原子保存角色资料及四类权限，版本冲突返回 409"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	RoleProfile
}

type RolePermissionSaveRes struct{}

type OpenAPIPermission struct {
	ServiceName string `json:"serviceName"`
	Registered  bool   `json:"registered"`
	Enabled     bool   `json:"enabled"`
	Code        string `json:"code"`
	Service     string `json:"service"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Credential  string `json:"credential"`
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
	UserId    int64   `json:"userId" v:"min:0#role_permission.preview_user_invalid"`
	DataScope int     `json:"dataScope" v:"required|in:1,2,3,4#role_permission.data_scope_required|role_permission.data_scope_invalid"`
	DeptIds   []int64 `json:"deptIds" v:"max-length:1000#role_permission.too_many_departments"`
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
