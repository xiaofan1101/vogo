package system

import "github.com/gogf/gf/v2/frame/g"

type FieldPermissionCatalogReq struct {
	g.Meta `path:"/field-permission/catalog" method:"get" tags:"角色管理" summary:"获取字段权限目录"`
}

type FieldPermissionCatalogRes struct {
	Resources []FieldPermissionResource `json:"resources"`
}

type FieldPermissionResource struct {
	Code   string                 `json:"code"`
	Name   string                 `json:"name"`
	Fields []FieldPermissionField `json:"fields"`
}

type FieldPermissionField struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Sensitive   bool   `json:"sensitive"`
	DefaultMode string `json:"defaultMode"`
}
