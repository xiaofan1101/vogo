package tenant

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	commerceservice "vogo/internal/service/commerce"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const subscriptionTestMonthlyPrice = 990

// subscriptionFixture 建一个有套餐、3 天后到期的租户，带一个业务一级菜单和「我的套餐」菜单。
func subscriptionFixture(t *testing.T) (context.Context, string) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	pkg := fmt.Sprintf("sp%d", snowflake.GenID())
	background := context.Background()
	if _, err := g.DB().Exec(background, "INSERT INTO public.tenant_package (id,name,code,status,monthly_price_cents,max_users) VALUES ($1,'标准版',$1,1,$2,20)", pkg, subscriptionTestMonthlyPrice); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(background, "UPDATE public.tenant SET package_id=$1, expire_at=$2 WHERE id=$3", pkg, time.Now().UTC().Add(60*time.Hour), tenant); err != nil {
		t.Fatal(err)
	}
	ctx := bizctx.WithValues(background, bizctx.Values{TenantID: tenant, UserID: snowflake.GenID()})
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, menu := range []do.AdminMenu{
			{Id: snowflake.GenID(), TenantId: tenant, Pid: 0, Level: 1, TreePath: "0/", Name: "System", Title: "系统管理", Path: "/system", Type: 1, Status: 1, Sort: 1},
			{Id: snowflake.GenID(), TenantId: tenant, Pid: 0, Level: 1, TreePath: "0/", Name: "MySubscription", Title: "我的套餐", Path: "/system/subscription", Type: 2, Status: 1, Sort: 2},
		} {
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menu).Insert(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.ExecContext(ctx, "DELETE FROM admin_menu WHERE tenant_id=$1", tenant)
			return err
		}); err != nil {
			t.Errorf("cleanup menus: %v", err)
		}
		for _, query := range []string{"DELETE FROM public.tenant_order WHERE tenant_id=$1", "UPDATE public.tenant SET package_id=NULL WHERE id=$1"} {
			if _, err := g.DB().Exec(context.Background(), query, tenant); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", pkg); err != nil {
			t.Errorf("cleanup package: %v", err)
		}
		cleanupPlatformRenewalNotices(t, tenant)
	})
	return ctx, tenant
}

func cleanupPlatformRenewalNotices(t *testing.T, tenant string) {
	t.Helper()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	pattern := "%（" + tenant + "）%"
	if err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM admin_notice_recipient WHERE tenant_id='default' AND notice_id IN (
			SELECT id FROM admin_notice WHERE tenant_id='default' AND source_key LIKE 'tenant-renewal-order:%' AND content LIKE $1)`, pattern); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM admin_notice WHERE tenant_id='default' AND source_key LIKE 'tenant-renewal-order:%' AND content LIKE $1", pattern)
		return err
	}); err != nil {
		t.Errorf("cleanup renewal notices: %v", err)
	}
}

// overviewInRequest 与请求事务一样，在租户上下文里读取我的套餐。
func overviewInRequest(t *testing.T, ctx context.Context, tenant string) *model.TenantSubscriptionOverview {
	t.Helper()
	var overview *model.TenantSubscriptionOverview
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		overview, err = NewTenantSubscriptionService().Overview(ctx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return overview
}

// 我的套餐概要：套餐名称和功能模块（不含「我的套餐」本身）、即将到期状态和剩余天数、配额、服务端计价的续费选项、待支付的续费申请。
func TestSubscriptionOverviewShowsOwnPackagePostgres(t *testing.T) {
	ctx, tenant := subscriptionFixture(t)
	overview := overviewInRequest(t, ctx, tenant)
	if overview.TenantId != tenant || overview.PackageName != "标准版" || overview.MonthlyPriceCents != subscriptionTestMonthlyPrice {
		t.Fatalf("unexpected package summary %+v", overview)
	}
	if len(overview.Modules) != 1 || overview.Modules[0].Name != "System" {
		t.Fatalf("modules must list business top-level menus only, got %+v", overview.Modules)
	}
	if overview.Lifecycle != model.TenantLifecycleExpiring || overview.ReadOnly || overview.RemainingDays == nil || *overview.RemainingDays != 3 {
		t.Fatalf("a tenant expiring in 60 hours must be expiring with 3 days left, got lifecycle=%s days=%v", overview.Lifecycle, overview.RemainingDays)
	}
	if len(overview.Quotas) != 3 || overview.Quotas[0].Key != "max_users" || overview.Quotas[0].Limit != 20 {
		t.Fatalf("quotas must include users, storage and the rate limit scale, got %+v", overview.Quotas)
	}
	if len(overview.RenewalOptions) != 4 || overview.RenewalOptions[1].Months != 3 || overview.RenewalOptions[1].AmountCents != 3*subscriptionTestMonthlyPrice {
		t.Fatalf("renewal options must be priced from the package, got %+v", overview.RenewalOptions)
	}
	if overview.PendingRenewal != nil {
		t.Fatalf("no renewal is pending yet, got %+v", overview.PendingRenewal)
	}

	order, err := commerceservice.New().TenantRenewalCreate(ctx, 6)
	if err != nil {
		t.Fatal(err)
	}
	overview = overviewInRequest(t, ctx, tenant)
	if overview.PendingRenewal == nil || overview.PendingRenewal.OrderId != order.OrderId || overview.PendingRenewal.AmountCents != 6*subscriptionTestMonthlyPrice {
		t.Fatalf("the pending renewal must be shown, got %+v", overview.PendingRenewal)
	}
}

// 平台租户没有套餐和到期时间，查看我的套餐时明确拒绝。
func TestSubscriptionOverviewRejectsThePlatformTenantPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	if _, err := NewTenantSubscriptionService().Overview(ctx); err == nil || !strings.Contains(err.Error(), "平台租户") {
		t.Fatalf("the platform tenant must be rejected, got %v", err)
	}
}

func TestSubscriptionLifecycleFollowsTenantStatus(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *gtime.Time { return gtime.New(now.Add(d)) }
	cases := []struct {
		name      string
		row       subscriptionTenantRow
		lifecycle string
		days      *int
		grace     bool
	}{
		{"permanent", subscriptionTenantRow{Status: consts.TenantStatusEnabled}, model.TenantLifecycleActive, nil, false},
		{"active", subscriptionTenantRow{Status: consts.TenantStatusEnabled, ExpireAt: at(30 * 24 * time.Hour)}, model.TenantLifecycleActive, intPtr(30), false},
		{"expiring", subscriptionTenantRow{Status: consts.TenantStatusEnabled, ExpireAt: at(25 * time.Hour)}, model.TenantLifecycleExpiring, intPtr(2), false},
		{"expired", subscriptionTenantRow{Status: consts.TenantStatusExpired, ExpireAt: at(-time.Hour)}, model.TenantLifecycleExpired, intPtr(0), false},
		{"grace", subscriptionTenantRow{Status: consts.TenantStatusGrace, ExpireAt: at(-time.Hour), GraceDays: 7}, model.TenantLifecycleGrace, intPtr(0), true},
		{"disabled", subscriptionTenantRow{Status: consts.TenantStatusDisabled, ExpireAt: at(time.Hour)}, model.TenantLifecycleDisabled, intPtr(1), false},
	}
	for _, tc := range cases {
		overview := &model.TenantSubscriptionOverview{}
		applySubscriptionLifecycle(overview, tc.row, now)
		if overview.Lifecycle != tc.lifecycle {
			t.Fatalf("%s: lifecycle=%s want %s", tc.name, overview.Lifecycle, tc.lifecycle)
		}
		if (overview.RemainingDays == nil) != (tc.days == nil) || (tc.days != nil && *overview.RemainingDays != *tc.days) {
			t.Fatalf("%s: remaining days=%v want %v", tc.name, overview.RemainingDays, tc.days)
		}
		if (overview.GraceEndsAt != "") != tc.grace {
			t.Fatalf("%s: grace end=%q", tc.name, overview.GraceEndsAt)
		}
	}
}

func intPtr(value int) *int { return &value }
