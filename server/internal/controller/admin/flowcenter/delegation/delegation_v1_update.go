package delegation

import (
	"context"

	"vogo/api/admin/flowcenter/delegation/v1"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Update(ctx context.Context, r *v1.UpdateReq) (*v1.UpdateRes, error) {
	return &v1.UpdateRes{}, c.flowCenterSvc.UpdateDelegation(ctx, fm.Delegation(r.Delegation))
}
