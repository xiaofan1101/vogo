package instances

import (
	"context"

	"vogo/api/admin/flowcenter/instances/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) GetOne(ctx context.Context, r *v1.GetOneReq) (*v1.GetOneRes, error) {
	d, e := c.flowCenterSvc.Detail(ctx, r.ID, fm.DetailPages(r.DetailPages))
	return adminflowcenterctrl.Reply[v1.GetOneRes](d, e)
}
