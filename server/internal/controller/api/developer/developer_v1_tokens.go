package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

func (c *ControllerV1) Tokens(ctx context.Context, req *v1.TokensReq) (*v1.TokensRes, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.openAPISvc.DeveloperAppTokens(ctx, caller, req.AppId)
	if err != nil {
		return nil, err
	}
	items, err := listItems[v1.TokenItem](out)
	if err != nil {
		return nil, err
	}
	return &v1.TokensRes{Items: items}, nil
}
