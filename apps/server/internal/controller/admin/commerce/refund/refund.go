package refund

import (
	"context"

	refundv1 "vogo/api/admin/commerce/refund/v1"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

// RefundListResponse 组装退款列表；原支付渠道类型名按请求语言翻译。
func RefundListResponse(ctx context.Context, output *model.CommerceRefundListOutput) *refundv1.GetListRes {
	items := make([]refundv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, refundv1.Item{
			Id: item.Id, TenantId: item.TenantId, OrderId: item.OrderId, OrderNo: item.OrderNo,
			AmountCents: item.AmountCents, Status: item.Status, Reason: item.Reason,
			RefundedAt: item.RefundedAt, CreatedAt: item.CreatedAt, Provider: item.Provider,
			ProviderTypeName: commerceservice.PaymentProviderTypeName(ctx, item.Provider),
			ProviderRefundNo: item.ProviderRefundNo, LastErrorCode: item.LastErrorCode,
			LastError: commerceservice.RefundErrorText(ctx, item.LastErrorCode),
		})
	}
	return &refundv1.GetListRes{Items: items, Total: output.Total}
}
