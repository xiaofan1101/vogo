package system

import (
	"context"
	"strconv"

	v1 "vogo/api/admin/system"
	systemservice "vogo/internal/service/system"
)

var Role = cRole{}

type cRole struct{}

// List 获取角色列表
func (c *cRole) List(ctx context.Context, req *v1.RoleListReq) (res *v1.RoleListRes, err error) {
	output, err := systemservice.Role().List(ctx, mapRoleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapRoleListOutput(output), nil
}

// Edit 创建或更新角色
func (c *cRole) Edit(ctx context.Context, req *v1.RoleEditReq) (res *v1.RoleEditRes, err error) {
	err = systemservice.Role().Edit(ctx, mapRoleEditInput(req))
	return &v1.RoleEditRes{}, err
}

// Delete 删除角色
func (c *cRole) Delete(ctx context.Context, req *v1.RoleDeleteReq) (res *v1.RoleDeleteRes, err error) {
	err = systemservice.Role().Delete(ctx, req.Ids)
	return &v1.RoleDeleteRes{}, err
}

// SetStatus 修改角色状态
func (c *cRole) SetStatus(ctx context.Context, req *v1.RoleStatusReq) (res *v1.RoleStatusRes, err error) {
	err = systemservice.Role().SetStatus(ctx, req.Ids, req.Status)
	return &v1.RoleStatusRes{}, err
}

// GetMenuIds 获取角色关联的菜单ID列表
func (c *cRole) GetMenuIds(ctx context.Context, req *v1.RoleMenuIdsReq) (res *v1.RoleMenuIdsRes, err error) {
	menuIds, err := systemservice.Role().GetMenuIds(ctx, req.RoleId)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(menuIds))
	for _, id := range menuIds {
		result = append(result, strconv.FormatInt(id, 10))
	}
	return &v1.RoleMenuIdsRes{MenuIds: result}, nil
}

func (c *cRole) FieldPermissionCatalog(ctx context.Context, req *v1.FieldPermissionCatalogReq) (*v1.FieldPermissionCatalogRes, error) {
	output := systemservice.Role().FieldPermissionCatalog()
	resources := make([]v1.FieldPermissionResource, 0, len(output.Resources))
	for _, resource := range output.Resources {
		fields := make([]v1.FieldPermissionField, 0, len(resource.Fields))
		for _, field := range resource.Fields {
			fields = append(fields, v1.FieldPermissionField{Code: field.Code, Name: field.Name, NameEn: field.NameEn, Group: field.Group, AllowedModes: field.AllowedModes, Sources: field.Sources, FixedReason: field.FixedReason, Sensitive: field.Sensitive, DefaultMode: field.DefaultMode})
		}
		resources = append(resources, v1.FieldPermissionResource{Code: resource.Code, Name: resource.Name, NameEn: resource.NameEn, Module: resource.Module, Permissions: resource.Permissions, Fields: fields})
	}
	return &v1.FieldPermissionCatalogRes{Resources: resources}, nil
}
