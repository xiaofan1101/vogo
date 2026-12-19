package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/library/listfilter"
	"vogo/internal/service/system/protection"
	systemrole "vogo/internal/service/system/role"
)

var Role = cRole{}

type cRole struct{}

// List 获取角色列表
func (c *cRole) List(ctx context.Context, req *v1.RoleListReq) (res *v1.RoleListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "role", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := systemrole.Role().List(ctx, mapRoleListInput(req))
	if err != nil {
		return nil, err
	}
	return mapRoleListOutput(output), nil
}

// Delete 删除角色
func (c *cRole) Delete(ctx context.Context, req *v1.RoleDeleteReq) (res *v1.RoleDeleteRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = systemrole.Role().Delete(ctx, req.Ids)
	return &v1.RoleDeleteRes{}, err
}

// SetStatus 修改角色状态
func (c *cRole) SetStatus(ctx context.Context, req *v1.RoleStatusReq) (res *v1.RoleStatusRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = systemrole.Role().SetStatus(ctx, req.Ids, req.Status)
	return &v1.RoleStatusRes{}, err
}

// AddMembers 把用户加入角色
func (c *cRole) AddMembers(ctx context.Context, req *v1.RoleMembersAddReq) (res *v1.RoleMembersAddRes, err error) {
	err = systemrole.Role().AddMembers(ctx, req.RoleId, req.UserIds)
	return &v1.RoleMembersAddRes{}, err
}

// RemoveMembers 把用户移出角色
func (c *cRole) RemoveMembers(ctx context.Context, req *v1.RoleMembersRemoveReq) (res *v1.RoleMembersRemoveRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = systemrole.Role().RemoveMembers(ctx, req.RoleId, req.UserIds)
	return &v1.RoleMembersRemoveRes{}, err
}
