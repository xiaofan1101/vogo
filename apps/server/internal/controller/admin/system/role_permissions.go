package system

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/service/system/protection"
	systemrole "vogo/internal/service/system/role"
)

func (c *cRole) Workspace(ctx context.Context, req *v1.RoleWorkspaceReq) (*v1.RoleWorkspaceRes, error) {
	output, err := systemrole.Role().PermissionWorkspace(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return roleWorkspaceResponse(output)
}

func roleWorkspaceResponse(output *model.RolePermissionWorkspace) (*v1.RoleWorkspaceRes, error) {
	// gconv.Scan leaves empty source slices untouched. Initialize every workspace
	// list so an empty catalog remains a JSON array for permission editors.
	res := &v1.RoleWorkspaceRes{
		CanGrantAllData: output.CanGrantAllData,
		MenuIds:         append([]string{}, output.Snapshot.MenuIds...),
		Version:         output.Snapshot.Version, CatalogVersion: output.CatalogVersion,
		// 与列表同一个转换：时间转成 UTC 的 RFC 3339（gconv 会转成不带时区的文字）。
		Role:  mapRoleItem(output.Snapshot.Role),
		Menus: []v1.RolePermissionMenu{}, Fields: []v1.FieldPermissionResource{},
		APIs: []v1.OpenAPIPermission{}, Departments: []v1.RolePermissionDept{},
	}
	if err := gconv.Scan(output.Menus, &res.Menus); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.Fields, &res.Fields); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.APIs, &res.APIs); err != nil {
		return nil, err
	}
	if err := gconv.Scan(output.Departments, &res.Departments); err != nil {
		return nil, err
	}
	return res, nil
}

func (c *cRole) SavePermissions(ctx context.Context, req *v1.RolePermissionSaveReq) (*v1.RolePermissionSaveRes, error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorPassword)
	if verifyErr != nil {
		return nil, verifyErr
	}
	if req.MenuIds == nil || req.DeptIds == nil || req.FieldPermissions == nil || req.APIPermissions == nil {
		return nil, inputerror.New(consts.CodeParamMissing, "validation.role_permissions_incomplete")
	}
	if req.CatalogVersion == "" || (req.Id > 0 && req.Version == "") {
		return nil, inputerror.New(consts.CodeParamMissing, "validation.role_versions_required")
	}
	if err := systemrole.Role().Edit(ctx, mapRoleEditInput(&req.RoleProfile)); err != nil {
		return nil, err
	}
	return &v1.RolePermissionSaveRes{}, nil
}

func (c *cRole) ScopePreview(ctx context.Context, req *v1.RoleScopePreviewReq) (*v1.RoleScopePreviewRes, error) {
	output, err := systemrole.Role().ScopePreview(ctx, model.RoleScopePreviewInput{UserId: req.UserId, DataScope: req.DataScope, DeptIds: req.DeptIds})
	if err != nil {
		return nil, err
	}
	res := &v1.RoleScopePreviewRes{}
	if err := gconv.Scan(output, res); err != nil {
		return nil, err
	}
	return res, nil
}
