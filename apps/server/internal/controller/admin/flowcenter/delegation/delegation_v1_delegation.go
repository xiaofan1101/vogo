package delegation

import (
	"context"

	"vogo/api/admin/flowcenter/delegation/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
)

func (c *ControllerV1) Delegation(ctx context.Context, _ *v1.DelegationReq) (*v1.DelegationRes, error) {
	d, e := c.flowCenterSvc.Delegation(ctx)
	return adminflowcenterctrl.Reply[v1.DelegationRes](d, e)
}
