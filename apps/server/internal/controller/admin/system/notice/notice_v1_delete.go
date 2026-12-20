package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// Delete 删除通知公告
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.noticeSvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
