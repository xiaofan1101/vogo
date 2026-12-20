package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/service/system/protection"
)

// Status 修改角色状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.roleSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
