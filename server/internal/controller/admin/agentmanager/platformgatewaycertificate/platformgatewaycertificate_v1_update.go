package platformgatewaycertificate

import (
	"context"

	"vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	status, err := c.agentManagerSvc.PlatformGatewayCertificateUpdate(ctx, req.CertificatePem, req.PrivateKeyPem)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{GatewayCertificateStatus: toAPIGatewayCertificateStatus(status)}, nil
}
