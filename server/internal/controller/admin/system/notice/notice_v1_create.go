package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// Create 新增通知公告
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	err = c.noticeSvc.Create(ctx, mapNoticeCreateInput(req))
	return &v1.CreateRes{}, err
}
