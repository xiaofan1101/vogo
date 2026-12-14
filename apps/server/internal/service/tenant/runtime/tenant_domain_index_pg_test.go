package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
)

// 后台登录页按访问的域名认租户：绑定的域名（大小写不敏感、可带端口）认到该租户，没绑定的域名认到平台租户。
func TestPublicConfigResolvesTenantByHostPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	domain := strings.ReplaceAll(tenantID, "_", "-") + ".admin.example.test"
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET domain = $1 WHERE id = $2", domain, tenantID); err != nil {
		t.Fatal(err)
	}

	got, err := Service().PublicConfig(ctx, &model.TenantPublicConfigInput{Host: strings.ToUpper(domain) + ":5666"})
	if err != nil || got.TenantId != tenantID {
		t.Fatalf("PublicConfig(bound host) = %+v, %v; want tenant %q", got, err, tenantID)
	}
	got, err = Service().PublicConfig(ctx, &model.TenantPublicConfigInput{Host: "other-" + domain})
	if err != nil || got.TenantId != consts.DefaultTenantId {
		t.Fatalf("PublicConfig(unbound host) = %+v, %v; want tenant %q", got, err, consts.DefaultTenantId)
	}
}

// 登录页和会员接口每次都按域名找租户，必须走唯一索引 uk_tenant_domain，否则租户多了每次都要扫全表。
func TestTenantDomainConditionUsesUniqueIndexPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 测试库租户很少，关掉全表扫描，让计划只取决于索引能不能用。
		if _, err := tx.Exec("SET LOCAL enable_seqscan = off"); err != nil {
			return err
		}
		plan, err := tx.GetAll("EXPLAIN (FORMAT JSON) SELECT id FROM public.tenant WHERE deleted_at IS NULL AND "+
			consts.TenantDomainCondition, "site.example.test")
		if err != nil {
			return err
		}
		raw, err := json.Marshal(plan.List())
		if err != nil {
			return err
		}
		if !strings.Contains(string(raw), "uk_tenant_domain") {
			return errors.New("tenant domain lookup does not use uk_tenant_domain: " + string(raw))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
