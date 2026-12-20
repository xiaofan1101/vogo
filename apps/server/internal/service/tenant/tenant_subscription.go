package tenant

import (
	"context"
	"math"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	commerceservice "vogo/internal/service/commerce"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/platformmenu"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// expiringWithin 是「即将到期」的提前量，与到期提醒任务的 7 天一致。
const expiringWithin = 7 * 24 * time.Hour

type TenantSubscriptionService struct {
	commerceSvc      *commerceservice.Service
	configSvc        *systemconfig.Service
	tenantRuntimeSvc *tenantruntime.Service
}

func NewTenantSubscriptionService() *TenantSubscriptionService {
	return &TenantSubscriptionService{
		commerceSvc:      commerceservice.New(),
		configSvc:        systemconfig.New(),
		tenantRuntimeSvc: tenantruntime.New(),
	}
}

type subscriptionTenantRow struct {
	Id        string      `json:"id"`
	Name      string      `json:"name"`
	Status    int         `json:"status"`
	PackageId string      `json:"package_id"`
	ExpireAt  *gtime.Time `json:"expire_at"`
	GraceDays int         `json:"grace_days"`
}

type subscriptionPackageRow struct {
	Id                string `json:"id"`
	Name              string `json:"name"`
	MonthlyPriceCents int64  `json:"monthly_price_cents"`
}

// Overview 返回当前租户的套餐概要；租户 ID 取登录上下文，平台租户没有套餐，明确拒绝。
func (s *TenantSubscriptionService) Overview(ctx context.Context) (*model.TenantSubscriptionOverview, error) {
	tenantId := bizctx.TenantID(ctx)
	if tenantId == "" {
		return nil, inputerror.Invalid("tenant.context_missing")
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_view_subscription"); err != nil {
		return nil, err
	}
	var tenant subscriptionTenantRow
	if err := pgmodel.Public(ctx, dao.Tenant).
		Fields("id, name, COALESCE(status, 1) AS status, COALESCE(package_id, '') AS package_id, expire_at, COALESCE(grace_days, 0) AS grace_days").
		Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").Scan(&tenant); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if tenant.Id == "" {
		return nil, inputerror.Invalid("tenant.not_found")
	}
	var pkg subscriptionPackageRow
	if tenant.PackageId != "" {
		if err := pgmodel.Public(ctx, dao.TenantPackage).Fields("id, name, monthly_price_cents").
			Where(do.TenantPackage{Id: tenant.PackageId}).WhereNull("deleted_at").Scan(&pkg); err != nil && !pgmodel.IsNoRows(err) {
			return nil, err
		}
	}
	modules, err := subscriptionModules(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	quotas, err := s.tenantRuntimeSvc.GetQuotas(ctx, tenantId, pkg.Id)
	if err != nil {
		return nil, err
	}
	pending, err := s.commerceSvc.TenantPendingRenewal(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	instruction, err := s.configSvc.RuntimeStringStrict(ctx, systemconfig.OfflinePaymentInstructionKey, "")
	if err != nil {
		return nil, err
	}
	overview := &model.TenantSubscriptionOverview{
		TenantId: tenant.Id, TenantName: tenant.Name,
		PackageId: pkg.Id, PackageName: pkg.Name, MonthlyPriceCents: pkg.MonthlyPriceCents, Currency: "CNY",
		Modules: modules, Status: tenant.Status, GraceDays: tenant.GraceDays,
		ReadOnly: tenant.Status == consts.TenantStatusExpired || tenant.Status == consts.TenantStatusGrace,
		Quotas:   quotas, PendingRenewal: pending, OfflinePaymentInstruction: instruction,
	}
	applySubscriptionLifecycle(overview, tenant, time.Now().UTC())
	// 没有套餐时无法计价，不提供续费选项，页面提示联系平台。
	if pkg.Id != "" {
		overview.RenewalOptions = commerceservice.RenewalOptions(pkg.MonthlyPriceCents)
	}
	return overview, nil
}

// applySubscriptionLifecycle 按租户状态和到期时间填写生命周期、到期时间、剩余天数和宽限期结束时间。
func applySubscriptionLifecycle(overview *model.TenantSubscriptionOverview, tenant subscriptionTenantRow, now time.Time) {
	switch tenant.Status {
	case consts.TenantStatusDisabled:
		overview.Lifecycle = model.TenantLifecycleDisabled
	case consts.TenantStatusExpired:
		overview.Lifecycle = model.TenantLifecycleExpired
	case consts.TenantStatusGrace:
		overview.Lifecycle = model.TenantLifecycleGrace
	default:
		overview.Lifecycle = model.TenantLifecycleActive
	}
	if tenant.ExpireAt == nil || tenant.ExpireAt.IsZero() {
		return
	}
	expireAt := tenant.ExpireAt.Time.UTC()
	overview.ExpireAt = expireAt.Format(time.RFC3339)
	remaining := expireAt.Sub(now)
	days := 0
	if remaining > 0 {
		days = int(math.Ceil(remaining.Hours() / 24))
	}
	overview.RemainingDays = &days
	if tenant.Status == consts.TenantStatusGrace {
		overview.GraceEndsAt = expireAt.AddDate(0, 0, tenant.GraceDays).Format(time.RFC3339)
	}
	// 状态仍是正常、但 7 天内到期（或到期任务还没来得及改状态）时显示「即将到期」。
	if overview.Lifecycle == model.TenantLifecycleActive && remaining <= expiringWithin {
		overview.Lifecycle = model.TenantLifecycleExpiring
	}
}

// subscriptionModules 返回租户的一级菜单作为套餐功能模块概要；租户菜单由套餐下发，平台专属菜单不会出现在租户下。
func subscriptionModules(ctx context.Context, tenantId string) ([]model.TenantSubscriptionModule, error) {
	var rows []struct {
		Name     string `json:"name"`
		Title    string `json:"title"`
		Icon     string `json:"icon"`
		Path     string `json:"path"`
		AuthCode string `json:"auth_code"`
	}
	if err := dao.AdminMenu.Ctx(ctx).Fields("name, title, icon, path, auth_code").
		Where(do.AdminMenu{TenantId: tenantId, Status: consts.StatusEnabled}).
		Where("pid", 0).WhereIn("type", []int{1, 2}).
		Order("sort ASC, id ASC").Scan(&rows); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	modules := make([]model.TenantSubscriptionModule, 0, len(rows))
	for _, row := range rows {
		if platformmenu.IsTenantBaselineRow(row.AuthCode, row.Path) {
			continue
		}
		modules = append(modules, model.TenantSubscriptionModule{Name: row.Name, Title: row.Title, Icon: row.Icon})
	}
	return modules, nil
}
