package dataexport

import (
	dataexportv1 "vogo/api/admin/tenant/dataexport/v1"
	"vogo/internal/model"
)

func tenantDataExportListResponse(output *model.TenantDataExportListOutput) *dataexportv1.GetListRes {
	items := make([]dataexportv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = dataexportv1.Item{
			Id: item.Id, Status: item.Status, Size: item.Size, Error: item.Error,
			CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: item.CreatedAt,
			FinishedAt: item.FinishedAt, ExpiresAt: item.ExpiresAt, Downloadable: item.Downloadable,
		}
	}
	return &dataexportv1.GetListRes{Items: items, Total: output.Total, RetentionDays: output.RetentionDays, HasUnfinished: output.HasUnfinished}
}
