package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) RuntimeEnvironmentList(ctx context.Context, req *adminapi.RuntimeEnvironmentListReq) (*adminapi.RuntimeEnvironmentListRes, error) {
	data, err := agentmanagerService.AgentManager().RuntimeEnvironmentList(ctx, agentmodel.RuntimeEnvironmentListInput{
		PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.RuntimeEnvironmentItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.RuntimeEnvironmentItem{
			Id: item.Id, Code: item.Code, Name: item.Name, Description: item.Description,
			IsDefault: item.IsDefault, Status: item.Status, NodeCount: item.NodeCount,
			OnlineCount: item.OnlineCount, UpdatedAt: item.UpdatedAt,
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
			Id: item.Id, Code: item.Code, Name: item.Name, IsDefault: item.IsDefault, TrustedExecution: item.TrustedExecution,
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
	err := agentmanagerService.AgentManager().RuntimeEnvironmentStatus(ctx, agentmodel.RuntimeEnvironmentStatusInput{Id: req.Id, Enabled: req.Enabled})
	return &adminapi.RuntimeEnvironmentStatusRes{}, err
}

func (c *cAgentManager) RuntimeEnvironmentDelete(ctx context.Context, req *adminapi.RuntimeEnvironmentDeleteReq) (*adminapi.RuntimeEnvironmentDeleteRes, error) {
	err := agentmanagerService.AgentManager().RuntimeEnvironmentDelete(ctx, req.Id)
	return &adminapi.RuntimeEnvironmentDeleteRes{}, err
}
