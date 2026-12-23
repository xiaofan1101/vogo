package alertevent

import (
	"context"

	"vogo/api/admin/jobcenter/alertevent/v1"
	"vogo/internal/library/pgmodel"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	data, err := c.jobCenterSvc.AlertEventList(ctx, jobmodel.AlertEventListInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, RuleId: req.RuleId, JobId: req.JobId,
		ExecutionId: req.ExecutionId, Channel: req.Channel, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			Id: item.Id, RuleId: item.RuleId, RuleName: item.RuleName, JobId: item.JobId, JobCode: item.JobCode, JobName: item.JobName,
			ExecutionId: item.ExecutionId, EventType: item.EventType, Channel: item.Channel, Receiver: item.Receiver,
			Status: item.Status, RetryCount: item.RetryCount, ScheduledAt: item.ScheduledAt, SentAt: item.SentAt,
			ErrorMessage: item.ErrorMessage, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
