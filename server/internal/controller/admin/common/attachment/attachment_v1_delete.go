package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// Delete 删除附件
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.attachmentSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
