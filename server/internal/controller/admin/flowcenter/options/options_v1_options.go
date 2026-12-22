package options

import (
	"context"

	"vogo/api/admin/flowcenter/options/v1"
	adminflowcenterctrl "vogo/internal/controller/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func (c *ControllerV1) Options(ctx context.Context, r *v1.OptionsReq) (*v1.OptionsRes, error) {
	items, e := c.flowCenterSvc.Options(ctx, fm.OptionQuery{Kind: r.Kind, Purpose: r.Purpose, Keyword: r.Keyword, IDs: r.Ids})
	return adminflowcenterctrl.Reply[v1.OptionsRes](struct{ Items []fm.Option }{items}, e)
}
