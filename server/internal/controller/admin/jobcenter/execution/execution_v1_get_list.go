package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	"vogo/internal/library/pgmodel"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	data, err := c.jobCenterSvc.ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		ExecutionId: req.ExecutionId, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo,
		JobId: req.JobId, Status: req.Status, TriggerType: req.TriggerType, StartedFrom: req.StartedFrom, StartedTo: req.StartedTo})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, toAPIExecutionItem(item))
	}
	return &v1.GetListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
