package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
)

func (c *ControllerV1) Sort(ctx context.Context, req *v1.SortReq) (*v1.SortRes, error) {
	err := c.memberSvc.MenuSort(ctx, req.Pid, req.OriginalIds, req.Ids)
	return &v1.SortRes{}, err
}
