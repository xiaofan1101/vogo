package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
	commonController "vogo/internal/controller/admin/common"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.agentManagerSvc.ConfigurationList(ctx, agentmodel.ConfigurationListInput{
		PageInput:     agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, AgentType: req.AgentType, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, RuntimeEnvironmentId: item.RuntimeEnvironmentId,
			EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			AgentType:               item.AgentType,
			CertificateAuthorityId:  item.CertificateAuthorityId,
			CertificateValidityDays: item.CertificateValidityDays,
			Revision:                item.Revision, Status: item.Status,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
