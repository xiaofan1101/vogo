package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
)

func (c *ControllerV1) Sort(ctx context.Context, req *v1.SortReq) (*v1.SortRes, error) {
	err := c.deptSvc.Sort(ctx, req.Pid, req.OriginalIds, req.Ids)
	return &v1.SortRes{}, err
}
