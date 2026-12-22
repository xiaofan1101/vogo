package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/model"
)

func (c *ControllerV1) Items(ctx context.Context, in *v1.ItemsReq) (*v1.ItemsRes, error) {
	items, total, err := c.identitySourceSvc.Items(ctx, identityQuery(in.Query))
	if err != nil {
		return nil, err
	}
	return adminsystemctrl.IdentityDTO[v1.ItemsRes](struct {
		Items []model.IdentitySyncItem
		Total int
	}{items, total})
}
