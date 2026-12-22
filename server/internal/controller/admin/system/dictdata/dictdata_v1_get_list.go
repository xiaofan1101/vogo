package dictdata

import (
	"context"

	"vogo/api/admin/system/dictdata/v1"
	"vogo/internal/library/listfilter"
)

// GetList 获取字典数据列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dictData", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.dictDataSvc.List(ctx, mapDictDataListInput(req))
	if err != nil {
		return nil, err
	}
	return mapDictDataListOutput(output), nil
}
