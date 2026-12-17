package system

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/service/queueops"
)

var Queue = cQueue{}

type cQueue struct{}

func (c *cQueue) Overview(ctx context.Context, _ *v1.QueueOverviewReq) (*v1.QueueOverviewRes, error) {
	output, err := queueops.QueueOps().Overview(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.QueueOverviewItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.QueueOverviewItem{Queue: item.Queue, Total: item.Total,
			Pending: item.Pending, Processing: item.Processing, Failed: item.Failed,
			OldestPendingSeconds: item.OldestPendingSeconds, LatestError: item.LatestError})
	}
	return &v1.QueueOverviewRes{Items: items}, nil
}

func (c *cQueue) List(ctx context.Context, req *v1.QueueListReq) (*v1.QueueListRes, error) {
	output, err := queueops.QueueOps().List(ctx, &model.QueueListInput{Page: req.Page, PageSize: req.PageSize, Queue: req.Queue, Status: req.Status, Keyword: req.Keyword})
	if err != nil {
		return nil, err
	}
	items := make([]v1.QueueItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.QueueItem{Queue: item.Queue, Id: item.Id, Subject: item.Subject, Status: item.Status,
			RetryCount: item.RetryCount, Error: item.Error, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
			CanRetry: item.CanRetry, CanCancel: item.CanCancel})
	}
	return &v1.QueueListRes{Items: items, Total: output.Total}, nil
}

func (c *cQueue) Retry(ctx context.Context, req *v1.QueueRetryReq) (*v1.QueueRetryRes, error) {
	return &v1.QueueRetryRes{}, queueops.QueueOps().Retry(ctx, req.Queue, req.Ids, ghttp.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeySessionVersion).Int64())
}

func (c *cQueue) Cancel(ctx context.Context, req *v1.QueueCancelReq) (*v1.QueueCancelRes, error) {
	return &v1.QueueCancelRes{}, queueops.QueueOps().Cancel(ctx, req.Queue, req.Ids, req.PendingOnly)
}
