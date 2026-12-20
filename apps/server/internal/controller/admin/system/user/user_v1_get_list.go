package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取用户列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "user", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.userSvc.List(ctx, mapUserListInput(req))
	if err != nil {
		return nil, err
	}
	return MapUserListOutput(output), nil
}
