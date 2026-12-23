package instances

import (
	"context"

	"vogo/api/admin/flowcenter/instances/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	"vogo/internal/library/pgmodel"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, r *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, r.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: r.KnownTotal, AnchorId: r.AnchorId, AnchorIndex: r.AnchorIndex})
	items, total, totalCapped, e := c.flowCenterSvc.Instances(pgmodel.WithCappedListTotal(ctx), fm.Query(r.Query))
	return adminflowcenterctrl.Reply[v1.GetListRes](struct {
		Items       []fm.Instance
		Total       int
		TotalCapped bool
	}{items, total, totalCapped}, e)
}
