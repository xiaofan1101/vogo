package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
)

// MembersAdd 把用户加入角色
func (c *ControllerV1) MembersAdd(ctx context.Context, req *v1.MembersAddReq) (res *v1.MembersAddRes, err error) {
	err = c.roleSvc.AddMembers(ctx, req.RoleId, req.UserIds)
	return &v1.MembersAddRes{}, err
}
