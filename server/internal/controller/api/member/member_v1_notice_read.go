package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) NoticeRead(ctx context.Context, req *v1.NoticeReadReq) (*v1.NoticeReadRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.NoticeReadRes{}, c.memberSvc.PortalNoticeRead(ctx, auth, req.Ids)
}
