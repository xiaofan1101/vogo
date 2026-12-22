package platformgatewaycertificate

import (
	"context"

	"vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
)

func (c *ControllerV1) Status(ctx context.Context, _ *v1.StatusReq) (*v1.StatusRes, error) {
	status, err := c.agentManagerSvc.PlatformGatewayCertificateStatus(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.StatusRes{GatewayCertificateStatus: toAPIGatewayCertificateStatus(status)}, nil
}
