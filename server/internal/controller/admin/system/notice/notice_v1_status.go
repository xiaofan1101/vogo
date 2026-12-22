package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// Status 修改通知公告状态
func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	err = c.noticeSvc.SetStatus(ctx, req.Ids, req.Status)
	return &v1.StatusRes{}, err
}
