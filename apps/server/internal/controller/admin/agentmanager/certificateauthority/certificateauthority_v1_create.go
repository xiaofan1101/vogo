package certificateauthority

import (
	"context"

	"vogo/api/admin/agentmanager/certificateauthority/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.agentManagerSvc.CertificateAuthorityCreate(ctx, agentmodel.CertificateAuthorityCreateInput{
		RuntimeEnvironmentId: req.EnvironmentId, Name: req.Name,
		CertificatePem: req.CertificatePem, PrivateKeyPem: req.PrivateKeyPem, Enabled: req.Enabled,
	})
	return &v1.CreateRes{Id: id}, err
}
