package openapi

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// committedDeveloper 是已提交的开发者数据，给要两个事务同时进行的并发测试用。
type committedDeveloper struct {
	tenant        string
	developer     int64
	app, tokenRow int64
	caller        model.OpenAPIDeveloperCaller
}

// newCommittedDeveloper 建租户并提交：开发者门户已打开，一个开发者有 apps 个启用的应用，最后一个应用有一把 Token。
func newCommittedDeveloper(t *testing.T, apps int) committedDeveloper {
	t.Helper()
	d := committedDeveloper{tenant: pgtest.NewTenant(t), developer: snowflake.GenID(), tokenRow: snowflake.GenID()}
	member := snowflake.GenID()
	d.caller = model.OpenAPIDeveloperCaller{TenantId: d.tenant, MemberId: member, EmailVerified: true}
	rows := []struct {
		table string
		data  any
	}{
		{dao.SysConfig.Table(), do.SysConfig{Id: snowflake.GenID(), TenantId: d.tenant, GroupName: systemconfig.OpenAPIGroup, Name: "portal", Key: systemconfig.OpenAPIDeveloperPortalEnabledKey, Value: "true", Status: 1}},
		{dao.TenantMember.Table(), do.TenantMember{Id: member, TenantId: d.tenant, UserId: fmt.Sprintf("c%09d", member%1e9), Username: fmt.Sprintf("dev_%d", member), Status: 1, LocalLoginEnabled: false}},
		{dao.OpenApiDeveloper.Table(), do.OpenApiDeveloper{Id: d.developer, TenantId: d.tenant, MemberId: member, DisplayName: "Partner", Status: 1}},
		{dao.OpenApiRegistration.Table(), do.OpenApiRegistration{Id: snowflake.GenID(), TenantId: d.tenant, Code: OpenAPIJobTrigger, Name: "Trigger", AuthMode: "token", Status: 1, DeveloperVisible: true, PublicKey: fmt.Sprintf("test-%d", snowflake.GenID())}},
	}
	for range apps {
		d.app = snowflake.GenID()
		rows = append(rows, struct {
			table string
			data  any
		}{dao.OpenApiApp.Table(), do.OpenApiApp{Id: d.app, TenantId: d.tenant, Name: "App", OwnerType: AppOwnerDeveloper, DeveloperId: d.developer, Status: AppStatusActive}})
	}
	rows = append(rows, struct {
		table string
		data  any
	}{dao.OpenApiToken.Table(), do.OpenApiToken{Id: d.tokenRow, TenantId: d.tenant, AppId: d.app, Name: "Token", TokenKey: fmt.Sprintf("test-%d", d.tokenRow), SecretHash: "unusable", Status: 1, ExpiresAt: gtime.New(time.Now().AddDate(0, 0, 60))}})
	if err := tenancy.WithTenantContext(context.Background(), d.tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, row := range rows {
			if _, err := tx.Model(row.table).Ctx(ctx).Data(row.data).Insert(); err != nil {
				return fmt.Errorf("%s: %w", row.table, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return d
}

// 两个请求同时新建第 10 个应用时只有一个能成功：先数再插要锁住开发者，否则两边都数到 9 个。
func TestConcurrentDeveloperAppsStayWithinTheLimitPostgres(t *testing.T) {
	d := newCommittedDeveloper(t, developerAppsMax-1)
	ctx := context.Background()
	create := func(ctx context.Context) error {
		_, err := New().CreateDeveloperApp(ctx, d.caller, model.OpenAPIDeveloperAppInput{Name: "Tenth", ApiCodes: []string{OpenAPIJobTrigger}})
		return err
	}
	second, err := pgtest.ContendWithHeldLocks(ctx, func(ctx context.Context, _ gdb.TX) error { return create(ctx) }, func() error { return create(ctx) })
	if err != nil {
		t.Fatalf("the first request must succeed: %v", err)
	}
	if second == nil {
		t.Error("the concurrent request exceeded the app limit")
	}
	count, err := g.DB().GetValue(ctx, "SELECT count(*) FROM shared.open_api_app WHERE tenant_id = $1", d.tenant)
	if err != nil || count.Int() != developerAppsMax {
		t.Errorf("apps = %d (err=%v), want %d", count.Int(), err, developerAppsMax)
	}
}

// 轮换 Token、记录最近使用时间和删除应用都先锁应用再锁 Token：顺序相反时两边会互相等待，数据库会让其中一个失败。
func TestTokenWritesLockTheAppBeforeTheTokenPostgres(t *testing.T) {
	expiry := time.Now().AddDate(0, 0, 60).Format(time.RFC3339)
	writes := map[string]func(ctx context.Context, tx gdb.TX, d committedDeveloper) error{
		"rotate": func(ctx context.Context, tx gdb.TX, d committedDeveloper) error {
			_, err := rotateTokenTx(ctx, tx, d.tenant, model.OpenAPITokenRotateInput{Id: d.tokenRow, Grace: "24h", ExpiresAt: expiry}, d.caller.MemberId, func(entity.OpenApiApp) error { return nil })
			return err
		},
		"last used": func(ctx context.Context, tx gdb.TX, d committedDeveloper) error {
			return touchManagedAPILastUsedTx(ctx, tx, model.OpenAPIAccess{TenantId: d.tenant, TokenId: d.tokenRow, AppId: d.app, Key: fmt.Sprintf("test-%d", d.tokenRow)})
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			d, ctx := newCommittedDeveloper(t, 1), context.Background()
			done := make(chan struct{})
			err := tenancy.WithTenantContext(ctx, d.tenant, func(txCtx context.Context, tx gdb.TX) error {
				if _, err := lockAppTx(txCtx, tx, d.tenant, d.app); err != nil {
					return err
				}
				holder, err := tx.GetValue("SELECT pg_backend_pid()")
				if err != nil {
					return err
				}
				go func() {
					defer close(done)
					if err := tenancy.WithTenantContext(ctx, d.tenant, func(ctx context.Context, tx gdb.TX) error { return write(ctx, tx, d) }); err != nil {
						t.Errorf("the waiting write failed: %v", err)
					}
				}()
				if err := pgtest.WaitForLockWaiter(ctx, holder.Int(), done); err != nil {
					return err
				}
				// 对方在等应用时不能已经占着 Token；NOWAIT 立刻报错，不等死锁检测。
				_, err = tx.Exec("SELECT 1 FROM open_api_token WHERE tenant_id = $1 AND id = $2 FOR UPDATE NOWAIT", d.tenant, d.tokenRow)
				return err
			})
			<-done
			if err != nil {
				t.Fatalf("the write held the token while waiting for the app: %v", err)
			}
		})
	}
}
