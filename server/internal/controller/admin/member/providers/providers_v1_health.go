package providers

import (
	"context"

	"vogo/api/admin/member/providers/v1"
)

func (c *ControllerV1) Health(ctx context.Context, req *v1.HealthReq) (*v1.HealthRes, error) {
	return mapOAuthHealth(c.memberAuthSvc.Health(ctx))
}
