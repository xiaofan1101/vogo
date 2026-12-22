package queue

import (
	"context"

	"vogo/api/admin/system/queue/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.queueOpsSvc.List(ctx, &model.QueueListInput{Page: req.Page, PageSize: req.PageSize, Queue: req.Queue, Status: req.Status, Keyword: req.Keyword})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{Queue: item.Queue, Id: item.Id, Subject: item.Subject, Status: item.Status,
			RetryCount: item.RetryCount, Error: item.Error, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
			CanRetry: item.CanRetry, CanCancel: item.CanCancel})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
