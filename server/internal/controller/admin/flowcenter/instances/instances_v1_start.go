package instances

import (
	"context"

	"vogo/api/admin/flowcenter/instances/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Start(ctx context.Context, r *v1.StartReq) (*v1.StartRes, error) {
	in, e := adminflowcenterctrl.Convert[fm.StartInput](r)
	if e != nil {
		return nil, e
	}
	id, e := c.flowCenterSvc.StartInstance(ctx, in)
	return &v1.StartRes{ID: id}, e
}
