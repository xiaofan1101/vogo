package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// Update 修改通知公告
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.noticeSvc.Update(ctx, mapNoticeUpdateInput(req))
	return &v1.UpdateRes{}, err
}
