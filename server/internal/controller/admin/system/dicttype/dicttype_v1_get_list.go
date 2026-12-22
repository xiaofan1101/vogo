package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取字典类型列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dictType", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.dictTypeSvc.List(ctx, mapDictTypeListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictTypeListOutput(output), nil
}
