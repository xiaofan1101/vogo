package contract

import (
	contractv1 "vogo/api/admin/commerce/contract/v1"
	"vogo/internal/model"
)

func ContractListResponse(output *model.CommerceContractListOutput) *contractv1.GetListRes {
	items := make([]contractv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, contractv1.Item{
			Id: item.Id, TenantId: item.TenantId, TenantName: item.TenantName,
			OrderId: item.OrderId, OrderNo: item.OrderNo, Name: item.Name,
			AttachmentId: item.AttachmentId, AttachmentUrl: item.AttachmentUrl,
			Status: item.Status, Remark: item.Remark, ReviewedAt: item.ReviewedAt,
			ArchivedAt: item.ArchivedAt, CreatedAt: item.CreatedAt,
		})
	}
	return &contractv1.GetListRes{Items: items, Total: output.Total}
}
