package health

import (
	"context"

	"vogo/api/admin/flowcenter/health/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Health(ctx context.Context, r *v1.HealthReq) (*v1.HealthRes, error) {
	d, n, e := c.flowCenterSvc.Health(ctx, fm.Query(r.Query))
	return adminflowcenterctrl.Reply[v1.HealthRes](struct {
		Items []fm.Issue
		Total int
	}{d, n}, e)
}
