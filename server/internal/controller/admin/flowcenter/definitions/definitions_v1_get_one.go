package definitions

import (
	"context"

	"vogo/api/admin/flowcenter/definitions/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) GetOne(ctx context.Context, r *v1.GetOneReq) (*v1.GetOneRes, error) {
	d, v, e := c.flowCenterSvc.Definition(ctx, r.ID, r.Launch)
	return adminflowcenterctrl.Reply[v1.GetOneRes](struct {
		Definition fm.Definition
		Versions   []fm.Version
	}{d, v}, e)
}
