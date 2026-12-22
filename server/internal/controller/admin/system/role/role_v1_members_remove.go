package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/service/system/protection"
)

// MembersRemove 把用户移出角色
func (c *ControllerV1) MembersRemove(ctx context.Context, req *v1.MembersRemoveReq) (res *v1.MembersRemoveRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.roleSvc.RemoveMembers(ctx, req.RoleId, req.UserIds)
	return &v1.MembersRemoveRes{}, err
}
