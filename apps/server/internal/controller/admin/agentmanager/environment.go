package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) RuntimeEnvironmentList(ctx context.Context, req *adminapi.RuntimeEnvironmentListReq) (*adminapi.RuntimeEnvironmentListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskEnvironment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := agentmanagerService.AgentManager().RuntimeEnvironmentList(ctx, agentmodel.RuntimeEnvironmentListInput{
		PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.RuntimeEnvironmentItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.RuntimeEnvironmentItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, TenantId: item.TenantId, Code: item.Code, Name: item.Name, Description: item.Description,
			IsDefault: item.IsDefault, Status: item.Status, NodeCount: item.NodeCount,
			OnlineCount: item.OnlineCount,
		})
	}
	return &adminapi.RuntimeEnvironmentListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) RuntimeEnvironmentOptions(ctx context.Context, _ *adminapi.RuntimeEnvironmentOptionsReq) (*adminapi.RuntimeEnvironmentOptionsRes, error) {
	data, err := agentmanagerService.AgentManager().RuntimeEnvironmentOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.RuntimeEnvironmentOption, 0, len(data))
	for _, item := range data {
		items = append(items, adminapi.RuntimeEnvironmentOption{
			Id: item.Id, Code: item.Code, Name: item.Name, IsDefault: item.IsDefault,
		})
	}
	return &adminapi.RuntimeEnvironmentOptionsRes{Items: items}, nil
}

func (c *cAgentManager) RuntimeEnvironmentSave(ctx context.Context, req *adminapi.RuntimeEnvironmentSaveReq) (*adminapi.RuntimeEnvironmentSaveRes, error) {
	id, err := agentmanagerService.AgentManager().RuntimeEnvironmentSave(ctx, agentmodel.RuntimeEnvironmentSaveInput{
		Id: req.Id, Code: req.Code, Name: req.Name, Description: req.Description, Enabled: req.Enabled,
	})
	return &adminapi.RuntimeEnvironmentSaveRes{Id: id}, err
}

func (c *cAgentManager) RuntimeEnvironmentStatus(ctx context.Context, req *adminapi.RuntimeEnvironmentStatusReq) (*adminapi.RuntimeEnvironmentStatusRes, error) {
	err := agentmanagerService.AgentManager().RuntimeEnvironmentStatus(ctx, agentmodel.RuntimeEnvironmentStatusInput{Ids: req.Ids, Enabled: req.Enabled})
	return &adminapi.RuntimeEnvironmentStatusRes{}, err
}

func (c *cAgentManager) RuntimeEnvironmentDelete(ctx context.Context, req *adminapi.RuntimeEnvironmentDeleteReq) (*adminapi.RuntimeEnvironmentDeleteRes, error) {
	err := agentmanagerService.AgentManager().RuntimeEnvironmentDelete(ctx, req.Ids)
	return &adminapi.RuntimeEnvironmentDeleteRes{}, err
}

func (c *cAgentManager) PlatformTenantOptions(ctx context.Context, req *adminapi.PlatformTenantOptionsReq) (*adminapi.PlatformTenantOptionsRes, error) {
	_ = req
	data, err := agentmanagerService.AgentManager().PlatformTenantOptions(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.PlatformTenantOption, 0, len(data))
	for _, item := range data {
		items = append(items, adminapi.PlatformTenantOption{Id: item.Id, Name: item.Name, Status: item.Status})
	}
	return &adminapi.PlatformTenantOptionsRes{Items: items}, nil
}

func (c *cAgentManager) PlatformRuntimeEnvironmentList(ctx context.Context, req *adminapi.PlatformRuntimeEnvironmentListReq) (*adminapi.PlatformRuntimeEnvironmentListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskEnvironment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := agentmanagerService.AgentManager().PlatformRuntimeEnvironmentList(ctx, agentmodel.PlatformRuntimeEnvironmentListInput{
		TenantId: req.TenantId,
		RuntimeEnvironmentListInput: agentmodel.RuntimeEnvironmentListInput{
			PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, Status: req.Status,
		},
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.RuntimeEnvironmentItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.RuntimeEnvironmentItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, TenantId: item.TenantId, Code: item.Code, Name: item.Name, Description: item.Description,
			IsDefault: item.IsDefault, Status: item.Status, NodeCount: item.NodeCount,
			OnlineCount: item.OnlineCount,
		})
	}
	return &adminapi.PlatformRuntimeEnvironmentListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) PlatformRuntimeEnvironmentSave(ctx context.Context, req *adminapi.PlatformRuntimeEnvironmentSaveReq) (*adminapi.PlatformRuntimeEnvironmentSaveRes, error) {
	id, err := agentmanagerService.AgentManager().PlatformRuntimeEnvironmentSave(ctx, agentmodel.PlatformRuntimeEnvironmentSaveInput{
		TenantId: req.TenantId,
		RuntimeEnvironmentSaveInput: agentmodel.RuntimeEnvironmentSaveInput{
			Id: req.Id, Code: req.Code, Name: req.Name, Description: req.Description, Enabled: req.Enabled,
		},
	})
	return &adminapi.PlatformRuntimeEnvironmentSaveRes{Id: id}, err
}

func (c *cAgentManager) PlatformRuntimeEnvironmentStatus(ctx context.Context, req *adminapi.PlatformRuntimeEnvironmentStatusReq) (*adminapi.PlatformRuntimeEnvironmentStatusRes, error) {
	err := agentmanagerService.AgentManager().PlatformRuntimeEnvironmentStatus(ctx, agentmodel.PlatformRuntimeEnvironmentStatusInput{
		TenantId:                      req.TenantId,
		RuntimeEnvironmentStatusInput: agentmodel.RuntimeEnvironmentStatusInput{Ids: req.Ids, Enabled: req.Enabled},
	})
	return &adminapi.PlatformRuntimeEnvironmentStatusRes{}, err
}

func (c *cAgentManager) PlatformRuntimeEnvironmentDelete(ctx context.Context, req *adminapi.PlatformRuntimeEnvironmentDeleteReq) (*adminapi.PlatformRuntimeEnvironmentDeleteRes, error) {
	err := agentmanagerService.AgentManager().PlatformRuntimeEnvironmentDelete(ctx, req.TenantId, req.Ids)
	return &adminapi.PlatformRuntimeEnvironmentDeleteRes{}, err
}
