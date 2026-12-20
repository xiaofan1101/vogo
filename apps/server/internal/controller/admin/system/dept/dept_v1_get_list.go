package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
)

// GetList 获取部门树
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	items, err := c.deptSvc.List(ctx)
	if err != nil {
		return nil, err
	}
	itemsOut := v1.GetListRes(mapDeptItems(items))
	return &itemsOut, nil
}
