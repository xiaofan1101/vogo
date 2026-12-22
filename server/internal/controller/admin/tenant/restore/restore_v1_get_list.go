package restore

import (
	"context"

	"vogo/api/admin/tenant/restore/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.tenantBackupSvc.ListRestores(ctx, &model.TenantRestoreListInput{
		BackupId: req.BackupId, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = tenantRestoreItem(item)
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
