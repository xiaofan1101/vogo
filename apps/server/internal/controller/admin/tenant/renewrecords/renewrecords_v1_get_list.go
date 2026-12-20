package renewrecords

import (
	"context"

	"vogo/api/admin/tenant/renewrecords/v1"
)

// GetList 获取租户续费记录
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.tenantSvc.RenewRecords(ctx, tenantRenewRecordListInput(req))
	if err != nil {
		return nil, err
	}
	return TenantRenewRecordListResponse(output), nil
}
