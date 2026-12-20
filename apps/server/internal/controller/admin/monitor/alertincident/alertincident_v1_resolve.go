package alertincident

import (
	"context"

	"vogo/api/admin/monitor/alertincident/v1"
)

func (c *ControllerV1) Resolve(ctx context.Context, req *v1.ResolveReq) (*v1.ResolveRes, error) {
	return &v1.ResolveRes{}, c.monitorSvc.AlertIncidentResolve(ctx, req.Id)
}
