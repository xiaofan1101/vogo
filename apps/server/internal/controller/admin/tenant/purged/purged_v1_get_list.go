package purged

import (
	"context"

	"vogo/api/admin/tenant/purged/v1"
	"vogo/internal/model"
)

// GetList 获取数据已清除的租户
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.tenantSvc.ListPurged(ctx, &model.TenantPurgedListInput{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword})
	if err != nil {
		return nil, err
	}
	return tenantPurgedListResponse(output), nil
}
