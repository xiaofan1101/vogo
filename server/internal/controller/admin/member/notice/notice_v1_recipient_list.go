package notice

import (
	"context"

	"vogo/api/admin/member/notice/v1"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) RecipientList(ctx context.Context, req *v1.RecipientListReq) (*v1.RecipientListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.memberSvc.NoticeRecipientList(ctx, &model.MemberNoticeRecipientInput{Page: req.Page, PageSize: req.PageSize,
		NoticeId: req.NoticeId, IsRead: req.IsRead})
	if err != nil {
		return nil, err
	}
	items := make([]v1.RecipientItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.RecipientItem{Id: item.Id, MemberId: item.MemberId, Username: item.Username,
			IsRead: item.IsRead, ReadAt: viewtime.Format(item.ReadAt), CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.RecipientListRes{Items: items, TotalCapped: output.TotalCapped, Total: output.Total}, nil
}
