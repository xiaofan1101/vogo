package dataexport

import (
	"context"

	"vogo/api/admin/tenant/dataexport/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

// GetList 查看本租户的数据导出记录
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dataExport", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.tenantDataExportSvc.List(ctx, &model.TenantDataExportListInput{Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return tenantDataExportListResponse(output), nil
}
