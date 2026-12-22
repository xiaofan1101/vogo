package notice

import (
	"context"

	"vogo/api/admin/member/notice/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.memberSvc.NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: req.Title, Content: req.Content,
		TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
