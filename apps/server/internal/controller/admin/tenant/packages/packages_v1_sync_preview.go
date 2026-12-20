package packages

import (
	"context"

	"vogo/api/admin/tenant/packages/v1"
)

// SyncPreview 预览套餐同步影响
func (c *ControllerV1) SyncPreview(ctx context.Context, req *v1.SyncPreviewReq) (res *v1.SyncPreviewRes, err error) {
	output, err := c.tenantPackageSvc.SyncPreview(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return tenantPackageSyncPreviewResponse(output), nil
}
