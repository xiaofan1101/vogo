package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	systemapi "vogo/api/admin/system"
)

type WorkspaceReq struct {
	g.Meta `path:"/workspace" method:"get" tags:"角色管理" summary:"读取角色权限工作区和真实授权目录"`
	Id     int64 `json:"id" v:"min:0#role_permission.id_invalid"`
}

type WorkspaceRes struct {
	CanGrantAllData bool                          `json:"canGrantAllData"`
	Role            Item                          `json:"role"`
	MenuIds         []string                      `json:"menuIds"`
	Version         string                        `json:"version"`
	CatalogVersion  string                        `json:"catalogVersion"`
	Menus           []PermissionMenu              `json:"menus"`
	Fields          []FieldPermissionResource     `json:"fields"`
	APIs            []systemapi.OpenAPIPermission `json:"apis"`
	Departments     []PermissionDept              `json:"departments"`
}
