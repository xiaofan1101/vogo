package certificateauthority

import (
	"context"

	"vogo/api/admin/agentmanager/certificateauthority/v1"
)

func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	err := c.agentManagerSvc.CertificateAuthorityDelete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
