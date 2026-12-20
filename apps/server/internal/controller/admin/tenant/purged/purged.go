package purged

import (
	purgedv1 "vogo/api/admin/tenant/purged/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantPurgedListResponse(output *model.TenantPurgedListOutput) *purgedv1.GetListRes {
	items := make([]purgedv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = purgedv1.Item{Id: item.Id, Name: item.Name, ArchivedAt: viewtime.Format(item.ArchivedAt)}
	}
	return &purgedv1.GetListRes{Items: items, Total: output.Total}
}
