package notice

import (
	"context"

	"vogo/api/admin/member/notice/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.memberSvc.NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: req.Id, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: req.Title, Content: req.Content, TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id}, nil
}
