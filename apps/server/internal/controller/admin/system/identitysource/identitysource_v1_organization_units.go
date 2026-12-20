package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/model"
)

func (c *ControllerV1) OrganizationUnits(ctx context.Context, in *v1.OrganizationUnitsReq) (*v1.OrganizationUnitsRes, error) {
	items, err := c.identitySourceSvc.OrganizationUnits(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return adminsystemctrl.IdentityDTO[v1.OrganizationUnitsRes](struct{ Items []model.IdentityOrgUnit }{items})
}
