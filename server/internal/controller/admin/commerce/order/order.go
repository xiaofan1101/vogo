package order

import (
	"context"

	orderv1 "vogo/api/admin/commerce/order/v1"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

// OrderListResponse 组装订单列表；支付渠道类型名按请求语言翻译。
func OrderListResponse(ctx context.Context, output *model.CommerceOrderListOutput) *orderv1.GetListRes {
	items := make([]orderv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, orderv1.Item{
			Id: item.Id, OrderNo: item.OrderNo, TenantId: item.TenantId, TenantName: item.TenantName,
			PackageId: item.PackageId, PackageName: item.PackageName, Subject: item.Subject,
			AmountCents: item.AmountCents, Currency: item.Currency, Months: item.Months, Status: item.Status,
			PayMethod: item.PayMethod, PayMethodTypeName: commerceservice.PaymentProviderTypeName(ctx, item.PayMethod),
			OrderType: item.OrderType, PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
			CanInvoice: item.CanInvoice, CanRefund: item.CanRefund,
		})
	}
	return &orderv1.GetListRes{Items: items, Total: output.Total}
}

func orderPayResponse(output *model.CommerceOrderPayOutput) *orderv1.PayRes {
	return &orderv1.PayRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}
}
