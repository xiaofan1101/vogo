package inbox

import (
	"context"

	"vogo/api/admin/system/inbox/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.noticeSvc.InboxList(ctx, model.NoticeInboxListInput{
		Keyword: req.Keyword, Category: req.SourceKind, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo,
		Page:       req.Page,
		PageSize:   req.PageSize,
		UnreadOnly: req.UnreadOnly,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{
			SourceKind: item.SourceKind,
			Id:         item.Id,
			NoticeId:   item.NoticeId,
			Title:      item.Title,
			Content:    item.Content,
			Type:       item.Type,
			IsRead:     item.IsRead,
			CreatedAt:  viewtime.Format(item.CreatedAt),

			FlowInstanceId: item.FlowInstanceId,
		})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, UnreadCount: output.UnreadCount}, nil
}
