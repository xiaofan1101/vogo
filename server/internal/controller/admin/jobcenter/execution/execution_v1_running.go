package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/viewtime"
)

// Running Task Agent 节点的运行中任务
func (c *ControllerV1) Running(ctx context.Context, req *v1.RunningReq) (*v1.RunningRes, error) {
	data, err := c.jobCenterSvc.NodeRunningExecutions(ctx, jobmodel.NodeRunningInput{
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, NodeId: req.NodeId, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	res := &v1.RunningRes{Items: make([]v1.RunningItem, 0, len(data.Items)), Total: data.Total, Hidden: data.Hidden}
	for _, item := range data.Items {
		res.Items = append(res.Items, v1.RunningItem{Id: item.Id, ExecutionId: item.ExecutionId, JobName: item.JobName,
			HandlerType: item.HandlerType, ShardIndex: item.ShardIndex, Status: item.Status,
			StartedAt: viewtime.Format(item.StartedAt), DurationMs: item.DurationMs})
	}
	return res, nil
}
