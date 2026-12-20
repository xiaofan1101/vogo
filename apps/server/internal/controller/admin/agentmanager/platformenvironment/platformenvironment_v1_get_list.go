package platformenvironment

import (
	"context"

	agentmanagerapi "vogo/api/admin/agentmanager"
	"vogo/api/admin/agentmanager/platformenvironment/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskEnvironment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := c.agentManagerSvc.PlatformRuntimeEnvironmentList(ctx, agentmodel.PlatformRuntimeEnvironmentListInput{
		TenantId: req.TenantId,
		RuntimeEnvironmentListInput: agentmodel.RuntimeEnvironmentListInput{
			PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, Status: req.Status,
		},
	})
	if err != nil {
		return nil, err
	}
	items := make([]agentmanagerapi.RuntimeEnvironmentItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, agentmanagerapi.RuntimeEnvironmentItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, TenantId: item.TenantId, Code: item.Code, Name: item.Name, Description: item.Description,
			IsDefault: item.IsDefault, Status: item.Status, NodeCount: item.NodeCount,
			OnlineCount: item.OnlineCount,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
