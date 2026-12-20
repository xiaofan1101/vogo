package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) Notices(ctx context.Context, req *v1.NoticesReq) (*v1.NoticesRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalNotices(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.NoticeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.NoticeItem{Id: item.Id, Title: item.Title, Content: item.Content, IsRead: item.IsRead,
			ReadAt: viewtime.Format(item.ReadAt), PublishedAt: viewtime.Format(item.PublishedAt)})
	}
	return &v1.NoticesRes{Items: items, Total: output.Total}, nil
}
