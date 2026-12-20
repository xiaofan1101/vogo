package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// Rename 重命名附件
func (c *ControllerV1) Rename(ctx context.Context, req *v1.RenameReq) (res *v1.RenameRes, err error) {
	err = c.attachmentSvc.Rename(ctx, req.Id, req.Name)
	return &v1.RenameRes{}, err
}
