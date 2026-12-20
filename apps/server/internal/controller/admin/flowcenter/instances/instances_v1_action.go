package instances

import (
	"context"

	"vogo/api/admin/flowcenter/instances/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Action(ctx context.Context, r *v1.ActionReq) (*v1.ActionRes, error) {
	in, e := adminflowcenterctrl.Convert[fm.ActionInput](r)
	if e != nil {
		return nil, e
	}
	return &v1.ActionRes{}, c.flowCenterSvc.Act(ctx, in)
}
