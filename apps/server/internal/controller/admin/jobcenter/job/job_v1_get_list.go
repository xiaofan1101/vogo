package job

import (
	"context"

	"vogo/api/admin/jobcenter/job/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "job", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := c.jobCenterSvc.JobList(ctx, jobmodel.JobListInput{Filters: req.Filters,
		PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, EnvironmentId: req.EnvironmentId,
		Status: req.Status, ScheduleType: req.TriggerType,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, EnvironmentId: item.EnvironmentId, EnvironmentName: item.EnvironmentName, Code: item.Code, Name: item.Name,
			ScheduleIssue: item.ScheduleIssue, ScheduleIssueAt: viewtime.Format(item.ScheduleIssueAt),
			LastExecutionStatus: item.LastExecutionStatus, LastSuccessAt: viewtime.Format(item.LastSuccessAt),
			TriggerType: item.ScheduleType, CronExpression: item.CronExpression, Timezone: item.Timezone, IntervalSeconds: item.IntervalSeconds,
			HandlerType: item.HandlerType, RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy,
			ApiTriggerEnabled: item.ApiTriggerEnabled, Status: item.Status, NextTriggerAt: viewtime.Format(item.NextTriggerAt), LastTriggeredAt: viewtime.Format(item.LastTriggeredAt)})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
