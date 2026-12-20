package subscription

import (
	subscriptionv1 "vogo/api/admin/tenant/subscription/v1"
	"vogo/internal/model"
)

func subscriptionOverviewResponse(output *model.TenantSubscriptionOverview) *subscriptionv1.OverviewRes {
	res := &subscriptionv1.OverviewRes{
		TenantId: output.TenantId, TenantName: output.TenantName,
		PackageId: output.PackageId, PackageName: output.PackageName,
		MonthlyPriceCents: output.MonthlyPriceCents, Currency: output.Currency,
		Modules: make([]subscriptionv1.Module, 0, len(output.Modules)),
		Status:  output.Status, Lifecycle: output.Lifecycle, ReadOnly: output.ReadOnly,
		ExpireAt: output.ExpireAt, RemainingDays: output.RemainingDays,
		GraceDays: output.GraceDays, GraceEndsAt: output.GraceEndsAt,
		Quotas:         make([]subscriptionv1.Quota, 0, len(output.Quotas)),
		RenewalOptions: make([]subscriptionv1.RenewalOption, 0, len(output.RenewalOptions)),
		OfflinePayment: output.OfflinePaymentInstruction,
	}
	for _, module := range output.Modules {
		res.Modules = append(res.Modules, subscriptionv1.Module{Name: module.Name, Title: module.Title, Icon: module.Icon})
	}
	for _, quota := range output.Quotas {
		res.Quotas = append(res.Quotas, subscriptionv1.Quota{Key: quota.Key, Limit: quota.Limit, CurrentUsage: quota.CurrentUsage, Percent: quota.Percent, WarnLevel: quota.WarnLevel})
	}
	for _, option := range output.RenewalOptions {
		res.RenewalOptions = append(res.RenewalOptions, subscriptionv1.RenewalOption{Months: option.Months, AmountCents: option.AmountCents})
	}
	if pending := output.PendingRenewal; pending != nil {
		res.PendingRenewal = &subscriptionv1.PendingRenewal{Id: pending.OrderId, OrderNo: pending.OrderNo, AmountCents: pending.AmountCents, Currency: pending.Currency, Months: pending.Months, CreatedAt: pending.CreatedAt}
	}
	return res
}
