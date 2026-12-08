package commerce

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
)

// 订单支付会给租户换套餐；新套餐允许自定义品牌时，租户的品牌立即生效，不等缓存过期。
func TestOrderPaymentRefreshesTheTenantBrandPostgres(t *testing.T) {
	const tenantLogo = "https://tenant.example.com/logo.png"
	tenantID := pgtest.NewTenant(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default", UserID: 1})
	packageID, orderID := "p"+suffix, "o"+suffix
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Data(do.TenantPackage{Id: packageID, Name: "品牌套餐", Code: packageID, AllowCustomBrand: true}).Insert(); err != nil {
			return err
		}
		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Data(do.TenantOrder{Id: orderID, TenantId: tenantID, PackageId: packageID, OrderNo: "O" + suffix, AmountCents: 500, Currency: "CNY", Months: 1, Status: commerceOrderStatusPending}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM public.tenant_renewal_record WHERE tenant_id=$1",
			"DELETE FROM public.tenant_payment WHERE tenant_id=$1",
			"DELETE FROM public.tenant_order WHERE tenant_id=$1",
			"DELETE FROM shared.sys_config WHERE tenant_id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), query, tenantID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_package WHERE id=$1", packageID); err != nil {
			t.Errorf("cleanup package: %v", err)
		}
	})
	// 租户此前保存过的 Logo；当前没有套餐，不生效。
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		def, _ := systemconfig.DefinitionFor(systemconfig.BrandLogoKey)
		return systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: tenantID, Key: def.Key, Value: tenantLogo, Name: i18n.Text(i18n.Default, systemconfig.NameKey(def.Key), nil), Group: def.Group, Type: string(def.Kind)})
	})
	if err != nil {
		t.Fatal(err)
	}
	if profile, err := systemconfig.Config().PublicProfileForTenant(ctx, tenantID); err != nil || profile.Brand.Logo == tenantLogo {
		t.Fatalf("setup: logo = %q err=%v", profile.Brand.Logo, err)
	}

	if _, err := (&sCommerce{}).completeOrderPayment(ctx, orderID, "manual", "TN"+suffix, nil); err != nil {
		t.Fatal(err)
	}
	profile, err := systemconfig.Config().PublicProfileForTenant(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Brand.Logo != tenantLogo {
		t.Fatalf("after paying for a package that allows custom branding the tenant logo must be used, got %q", profile.Brand.Logo)
	}
}
