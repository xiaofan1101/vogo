package dataexport

import (
	"context"

	"vogo/api/admin/tenant/dataexport/v1"
)

// Create 排队导出本租户的全部数据
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	output, err := c.tenantDataExportSvc.Create(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: output.Id, Status: output.Status}, nil
}
