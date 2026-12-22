package provision

import (
	provisionv1 "vogo/api/admin/tenant/provision/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func tenantProvisionListResponse(output *model.TenantProvisionListOutput) *provisionv1.GetListRes {
	items := make([]provisionv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = provisionv1.Item{
			Id: item.Id, Name: item.Name, State: item.State, Error: item.Error, CreatedAt: viewtime.Format(item.CreatedAt),
		}
	}
	return &provisionv1.GetListRes{Items: items}
}
