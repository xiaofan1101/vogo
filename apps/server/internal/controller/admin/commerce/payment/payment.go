package payment

import (
	"context"

	paymentv1 "vogo/api/admin/commerce/payment/v1"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

// PaymentListResponse 组装支付流水列表；支付渠道类型名按请求语言翻译。
func PaymentListResponse(ctx context.Context, output *model.CommercePaymentListOutput) *paymentv1.GetListRes {
	items := make([]paymentv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, paymentv1.Item{
			Id: item.Id, TenantId: item.TenantId, OrderId: item.OrderId, OrderNo: item.OrderNo,
			Provider: item.Provider, ProviderTypeName: commerceservice.PaymentProviderTypeName(ctx, item.Provider),
			ProviderTradeNo: item.ProviderTradeNo, AmountCents: item.AmountCents,
			Status: item.Status, PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
			Remark: item.Remark, ConfirmedByName: item.ConfirmedByName, ConfirmedAt: item.ConfirmedAt,
		})
	}
	return &paymentv1.GetListRes{Items: items, Total: output.Total}
}
