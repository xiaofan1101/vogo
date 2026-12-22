package changes

import (
	"context"

	"vogo/api/admin/system/changes/v1"
)

func (c *ControllerV1) SecurityChanges(ctx context.Context, req *v1.SecurityChangesReq) (res *v1.SecurityChangesRes, err error) {
	out, err := c.listChanges(ctx, req.Section, req.Key, req.Page, req.PageSize, req.SortBy, req.SortDirection)
	if err != nil {
		return nil, err
	}
	return &v1.SecurityChangesRes{Items: out.Items, Total: out.Total}, nil
}
