package definitions

import (
	"context"

	"vogo/api/admin/flowcenter/definitions/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	"vogo/internal/library/listfilter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, r *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "flowDefinition", r.SortBy, r.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	items, total, e := c.flowCenterSvc.Definitions(ctx, fm.Query(r.Query))
	return adminflowcenterctrl.Reply[v1.GetListRes](struct {
		Items []fm.Definition
		Total int
	}{items, total}, e)
}
