package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// RestoreRenameHandled 把恢复备份时的自动改名标记为已处理。
func (c *ControllerV1) RestoreRenameHandled(ctx context.Context, req *v1.RestoreRenameHandledReq) (res *v1.RestoreRenameHandledRes, err error) {
	err = c.userSvc.MarkRestoreRenameHandled(ctx, req.Id)
	return &v1.RestoreRenameHandledRes{}, err
}
