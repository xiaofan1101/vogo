package menu

import (
	"context"

	"vogo/api/admin/system/menu/v1"
)

// Sort 调整同级菜单顺序
func (c *ControllerV1) Sort(ctx context.Context, req *v1.SortReq) (res *v1.SortRes, err error) {
	err = c.menuSvc.Sort(ctx, req.Pid, req.OriginalIds, req.Ids)
	return &v1.SortRes{}, err
}
