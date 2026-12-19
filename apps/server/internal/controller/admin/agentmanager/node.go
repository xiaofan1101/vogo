package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) NodeList(ctx context.Context, req *adminapi.NodeListReq) (*adminapi.NodeListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskNode", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := agentmanagerService.AgentManager().NodeList(ctx, agentmodel.NodeListInput{
		PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword,
		RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.NodeItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.NodeItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, AgentType: item.AgentType, MachineId: item.MachineId, AgentId: item.AgentId,
			Name: item.Name, Hostname: item.Hostname, Ip: item.Ip, Version: item.Version, Os: item.Os, Arch: item.Arch,
			Labels: item.Labels, Capabilities: item.Capabilities, TotalSlots: item.TotalSlots,
			AvailableSlots: item.AvailableSlots, ConfigRevision: item.ConfigRevision, Status: item.Status,
			DrainRequested: item.DrainRequested, RegisteredAt: item.RegisteredAt, LastSeenAt: item.LastSeenAt, CredentialExpiresAt: item.CredentialExpiresAt,
			CertificateFingerprint: item.CertificateFingerprint,
		})
	}
	return &adminapi.NodeListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) NodeApprove(ctx context.Context, req *adminapi.NodeApproveReq) (*adminapi.NodeApproveRes, error) {
	err := agentmanagerService.AgentManager().NodeApprove(ctx, agentmodel.NodeApproveInput{Id: req.Id})
	return &adminapi.NodeApproveRes{}, err
}

func (c *cAgentManager) NodeStatus(ctx context.Context, req *adminapi.NodeStatusReq) (*adminapi.NodeStatusRes, error) {
	err := agentmanagerService.AgentManager().NodeStatus(ctx, agentmodel.NodeStatusInput{Ids: req.Ids, Enabled: req.Enabled})
	return &adminapi.NodeStatusRes{}, err
}

func (c *cAgentManager) NodeDrain(ctx context.Context, req *adminapi.NodeDrainReq) (*adminapi.NodeDrainRes, error) {
	err := agentmanagerService.AgentManager().NodeDrain(ctx, agentmodel.NodeDrainInput{Id: req.Id, Draining: req.Draining})
	return &adminapi.NodeDrainRes{}, err
}

func (c *cAgentManager) NodeDelete(ctx context.Context, req *adminapi.NodeDeleteReq) (*adminapi.NodeDeleteRes, error) {
	err := agentmanagerService.AgentManager().NodeDelete(ctx, req.Ids)
	return &adminapi.NodeDeleteRes{}, err
}
