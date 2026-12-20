package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.agentManagerSvc.ConfigurationCreate(ctx, agentmodel.ConfigurationCreateInput{
		RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType,
		CertificateAuthorityId:  req.CertificateAuthorityId,
		CertificateValidityDays: req.CertificateValidityDays, Enabled: req.Enabled,
	})
	return &v1.CreateRes{Id: id}, err
}
