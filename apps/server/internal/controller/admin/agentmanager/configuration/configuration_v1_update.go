package configuration

import (
	"context"

	"vogo/api/admin/agentmanager/configuration/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.agentManagerSvc.ConfigurationUpdate(ctx, agentmodel.ConfigurationUpdateInput{Id: req.Id, ConfigurationCreateInput: agentmodel.ConfigurationCreateInput{RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType, CertificateAuthorityId: req.CertificateAuthorityId, CertificateValidityDays: req.CertificateValidityDays, Enabled: req.Enabled}})
	return &v1.UpdateRes{Id: id}, err
}
