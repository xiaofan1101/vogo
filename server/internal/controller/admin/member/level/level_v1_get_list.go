package level

import (
	"context"

	"vogo/api/admin/member/level/v1"
	"vogo/internal/library/listfilter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberLevel", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.memberSvc.LevelList(ctx, mapMemberLevelListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberLevelListOutput(output), nil
}
