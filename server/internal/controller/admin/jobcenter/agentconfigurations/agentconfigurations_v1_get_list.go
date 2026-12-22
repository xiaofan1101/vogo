package agentconfigurations

import (
	"context"

	"vogo/api/admin/jobcenter/agentconfigurations/v1"
	commonController "vogo/internal/controller/admin/common"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.jobCenterSvc.TaskAgentConfigurationList(ctx, jobmodel.TaskAgentConfigurationListInput{Filters: req.Filters,
		PageInput:     jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.EnvironmentId,
			EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			RouteStrategy: item.RouteStrategy, BlockStrategy: item.BlockStrategy,
			MaxConcurrency: item.MaxConcurrency,
			Settings:       item.Settings, Revision: item.Revision, Status: item.Status,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
