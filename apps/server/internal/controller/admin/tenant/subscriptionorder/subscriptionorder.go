package subscriptionorder

import (
	"context"

	subscriptionorderv1 "vogo/api/admin/tenant/subscriptionorder/v1"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

// subscriptionOrderListResponse 组装本租户订单列表；支付渠道类型名按请求语言翻译。
func subscriptionOrderListResponse(ctx context.Context, output *model.CommerceOrderListOutput) *subscriptionorderv1.GetListRes {
	items := make([]subscriptionorderv1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, subscriptionorderv1.Item{
			Id: item.Id, OrderNo: item.OrderNo, OrderType: item.OrderType, PackageName: item.PackageName,
			Subject: item.Subject, AmountCents: item.AmountCents, Currency: item.Currency, Months: item.Months,
			Status: item.Status, PayMethod: item.PayMethod, PayMethodTypeName: commerceservice.PaymentProviderTypeName(ctx, item.PayMethod),
			PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
		})
	}
	return &subscriptionorderv1.GetListRes{Items: items, Total: output.Total}
}
