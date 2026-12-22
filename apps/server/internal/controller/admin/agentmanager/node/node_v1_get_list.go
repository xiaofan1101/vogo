package node

import (
	"context"

	"vogo/api/admin/agentmanager/node/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskNode", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := c.agentManagerSvc.NodeList(ctx, agentmodel.NodeListInput{
		PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword,
		RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, AgentType: item.AgentType, MachineId: item.MachineId, AgentId: item.AgentId,
			Name: item.Name, Hostname: item.Hostname, Ip: item.Ip, Version: item.Version, Os: item.Os, Arch: item.Arch,
			Labels: item.Labels, Capabilities: item.Capabilities, TotalSlots: item.TotalSlots,
			AvailableSlots: item.AvailableSlots, ConfigRevision: item.ConfigRevision, CurrentConfigRevision: item.CurrentConfigRevision, Status: item.Status,
			DrainRequested: item.DrainRequested, RegisteredAt: item.RegisteredAt, LastSeenAt: item.LastSeenAt, CredentialExpiresAt: item.CredentialExpiresAt,
			CertificateFingerprint: item.CertificateFingerprint,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
