package notice

import (
	"context"

	"vogo/api/admin/member/notice/v1"
)

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (*v1.StatusRes, error) {
	return &v1.StatusRes{}, c.memberSvc.NoticeStatus(ctx, req.Ids, req.Status)
}
