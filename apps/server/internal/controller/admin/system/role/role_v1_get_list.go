package role

import (
	"context"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取角色列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "role", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.roleSvc.List(ctx, mapRoleListInput(req))
	if err != nil {
		return nil, err
	}
	return MapRoleListOutput(output), nil
}
