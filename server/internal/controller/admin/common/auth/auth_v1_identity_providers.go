package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
)

func (c *ControllerV1) IdentityProviders(ctx context.Context, in *v1.IdentityProvidersReq) (*v1.IdentityProvidersRes, error) {
	items, err := c.identitySourceSvc.Providers(ctx)
	out := v1.IdentityProvidersRes{}
	for _, item := range items {
		out = append(out, v1.IdentityPublicProvider{ID: item.ID, Name: item.Name, Kind: item.Kind})
	}
	return &out, err
}
