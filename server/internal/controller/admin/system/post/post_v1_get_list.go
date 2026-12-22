package post

import (
	"context"

	"vogo/api/admin/system/post/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取岗位列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "post", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.postSvc.List(ctx, mapPostListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPostListOutput(output), nil
}
