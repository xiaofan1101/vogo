package certificateauthority

import (
	"context"

	"vogo/api/admin/agentmanager/certificateauthority/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.agentManagerSvc.CertificateAuthorityUpdate(ctx, agentmodel.CertificateAuthorityUpdateInput{Id: req.Id, CertificateAuthorityCreateInput: agentmodel.CertificateAuthorityCreateInput{RuntimeEnvironmentId: req.EnvironmentId, Name: req.Name, CertificatePem: req.CertificatePem, PrivateKeyPem: req.PrivateKeyPem, Enabled: req.Enabled}})
	return &v1.UpdateRes{Id: id}, err
}
