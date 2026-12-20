package definitions

import (
	"context"

	"vogo/api/admin/flowcenter/definitions/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Create(ctx context.Context, r *v1.CreateReq) (*v1.CreateRes, error) {
	in, e := adminflowcenterctrl.Convert[fm.DefinitionCreateInput](r)
	if e != nil {
		return nil, e
	}
	id, e := c.flowCenterSvc.CreateDefinition(ctx, in)
	return &v1.CreateRes{ID: id}, e
}
