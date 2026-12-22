package definitions

import (
	"context"

	"vogo/api/admin/flowcenter/definitions/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Update(ctx context.Context, r *v1.UpdateReq) (*v1.UpdateRes, error) {
	in, e := adminflowcenterctrl.Convert[fm.DefinitionUpdateInput](r)
	if e != nil {
		return nil, e
	}
	id, e := c.flowCenterSvc.UpdateDefinition(ctx, in)
	return &v1.UpdateRes{ID: id}, e
}
