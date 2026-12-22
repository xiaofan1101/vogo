package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
	"vogo/internal/service/system/protection"
)

// Status 修改菜单状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorCode)
	if verifyErr != nil {
		return nil, verifyErr
	}
	err = c.menuSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
