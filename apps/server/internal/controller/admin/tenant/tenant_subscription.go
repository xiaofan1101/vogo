package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
	tenantservice "vogo/internal/service/tenant"
)

// TenantSubscription 是「我的套餐」：租户查看本租户套餐、订单并申请续费。
var TenantSubscription = cTenantSubscription{}

type cTenantSubscription struct{}

// Overview 查看本租户的套餐、到期和配额
func (c *cTenantSubscription) Overview(ctx context.Context, req *v1.SubscriptionOverviewReq) (res *v1.SubscriptionOverviewRes, err error) {
	output, err := tenantservice.TenantSubscription().Overview(ctx)
	if err != nil {
		return nil, err
	}
	return subscriptionOverviewResponse(output), nil
}

// OrderList 查看本租户的订单
func (c *cTenantSubscription) OrderList(ctx context.Context, req *v1.SubscriptionOrderListReq) (res *v1.SubscriptionOrderListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "subscription", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().TenantOrderList(ctx, &model.TenantOwnOrderListInput{Page: req.Page, PageSize: req.PageSize, Status: req.Status})
	if err != nil {
		return nil, err
	}
	return subscriptionOrderListResponse(ctx, output), nil
}

// Renew 申请续费
func (c *cTenantSubscription) Renew(ctx context.Context, req *v1.SubscriptionRenewReq) (res *v1.SubscriptionRenewRes, err error) {
	output, err := commerceservice.Commerce().TenantRenewalCreate(ctx, req.Months)
	if err != nil {
		return nil, err
	}
	return &v1.SubscriptionRenewRes{OrderId: output.OrderId, OrderNo: output.OrderNo, AmountCents: output.AmountCents, Months: output.Months}, nil
}

// OrderCancel 取消待支付的续费申请
func (c *cTenantSubscription) OrderCancel(ctx context.Context, req *v1.SubscriptionOrderCancelReq) (res *v1.SubscriptionOrderCancelRes, err error) {
	output, err := commerceservice.Commerce().TenantRenewalCancel(ctx, req.OrderId)
	if err != nil {
		return nil, err
	}
	return &v1.SubscriptionOrderCancelRes{OrderId: output.OrderId, Status: output.Status}, nil
}

func subscriptionOverviewResponse(output *model.TenantSubscriptionOverview) *v1.SubscriptionOverviewRes {
	res := &v1.SubscriptionOverviewRes{
		TenantId: output.TenantId, TenantName: output.TenantName,
		PackageId: output.PackageId, PackageName: output.PackageName,
		MonthlyPriceCents: output.MonthlyPriceCents, Currency: output.Currency,
		Modules: make([]v1.SubscriptionModule, 0, len(output.Modules)),
		Status:  output.Status, Lifecycle: output.Lifecycle, ReadOnly: output.ReadOnly,
		ExpireAt: output.ExpireAt, RemainingDays: output.RemainingDays,
		GraceDays: output.GraceDays, GraceEndsAt: output.GraceEndsAt,
		Quotas:         make([]v1.SubscriptionQuota, 0, len(output.Quotas)),
		RenewalOptions: make([]v1.RenewalOption, 0, len(output.RenewalOptions)),
		OfflinePayment: output.OfflinePaymentInstruction,
	}
	for _, module := range output.Modules {
		res.Modules = append(res.Modules, v1.SubscriptionModule{Name: module.Name, Title: module.Title, Icon: module.Icon})
	}
	for _, quota := range output.Quotas {
		res.Quotas = append(res.Quotas, v1.SubscriptionQuota{Key: quota.Key, Limit: quota.Limit, CurrentUsage: quota.CurrentUsage, Percent: quota.Percent, WarnLevel: quota.WarnLevel})
	}
	for _, option := range output.RenewalOptions {
		res.RenewalOptions = append(res.RenewalOptions, v1.RenewalOption{Months: option.Months, AmountCents: option.AmountCents})
	}
	if pending := output.PendingRenewal; pending != nil {
		res.PendingRenewal = &v1.PendingRenewal{Id: pending.OrderId, OrderNo: pending.OrderNo, AmountCents: pending.AmountCents, Currency: pending.Currency, Months: pending.Months, CreatedAt: pending.CreatedAt}
	}
	return res
}

// subscriptionOrderListResponse 组装本租户订单列表；支付渠道类型名按请求语言翻译。
func subscriptionOrderListResponse(ctx context.Context, output *model.CommerceOrderListOutput) *v1.SubscriptionOrderListRes {
	items := make([]v1.SubscriptionOrderItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.SubscriptionOrderItem{
			Id: item.Id, OrderNo: item.OrderNo, OrderType: item.OrderType, PackageName: item.PackageName,
			Subject: item.Subject, AmountCents: item.AmountCents, Currency: item.Currency, Months: item.Months,
			Status: item.Status, PayMethod: item.PayMethod, PayMethodTypeName: commerceservice.PaymentProviderTypeName(ctx, item.PayMethod),
			PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.SubscriptionOrderListRes{Items: items, Total: output.Total}
}
