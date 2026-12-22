package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	item, err := c.noticeSvc.InboxDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetOneRes{Item: v1.Item{Id: item.Id, NoticeId: item.NoticeId, Title: item.Title, Content: item.Content, Type: item.Type, IsRead: item.IsRead, CreatedAt: viewtime.Format(item.CreatedAt), SourceKind: item.SourceKind, FlowInstanceId: item.FlowInstanceId}}, nil
}
