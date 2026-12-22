package identitysource

import (
	"context"

	"vogo/api/admin/system/identitysource/v1"
)

func (c *ControllerV1) Accounts(ctx context.Context, in *v1.AccountsReq) (*v1.AccountsRes, error) {
	items, total, err := c.identitySourceSvc.Accounts(ctx, identityQuery(in.Query))
	if err != nil {
		return nil, err
	}
	return identityAccountsResponse(items, total)
}
