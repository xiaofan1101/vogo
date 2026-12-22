package invoice

import (
	invoicev1 "vogo/api/admin/commerce/invoice/v1"
	"vogo/internal/model"
)

func InvoiceListResponse(output *model.CommerceInvoiceListOutput) *invoicev1.GetListRes {
	items := make([]invoicev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, invoicev1.Item{
			Id: item.Id, TenantId: item.TenantId, TenantName: item.TenantName,
			OrderId: item.OrderId, OrderNo: item.OrderNo, Title: item.Title, TaxNo: item.TaxNo,
			InvoiceNo: item.InvoiceNo, AmountCents: item.AmountCents, Status: item.Status,
			Remark: item.Remark, AttachmentId: item.AttachmentId, FileUrl: item.FileUrl,
			IssuedAt: item.IssuedAt, CreatedAt: item.CreatedAt,
		})
	}
	return &invoicev1.GetListRes{Items: items, Total: output.Total}
}
