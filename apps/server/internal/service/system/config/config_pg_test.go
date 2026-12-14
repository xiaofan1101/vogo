package config

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/observability"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// insertRuntimeConfigTx 在 tx 里以 tenantId 的租户上下文写一条配置。
func insertRuntimeConfigTx(ctx context.Context, tx gdb.TX, tenantId, key, value string, status int) error {
	if err := tenancy.SetTenantScopeTx(ctx, tx, tenantId); err != nil {
		return err
	}
	_, err := dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{
		Id: snowflake.GenID(), TenantId: tenantId, Name: "运行配置读取回归", Key: key, Value: value, Status: status,
	}).Insert()
	return err
}

// commitPlatformTimezone 提交平台的系统时区配置，测试结束删除。
func commitPlatformTimezone(t *testing.T, timezone string) {
	t.Helper()
	id := snowflake.GenID()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.sys_config WHERE id=$1", id); err != nil {
			t.Errorf("cleanup system timezone: %v", err)
		}
	})
	if err := tenancy.Service().WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{
			Id: id, TenantId: consts.DefaultTenantId, GroupName: "basic", Name: "系统时区", Key: "system.timezone", Value: timezone, Status: consts.StatusEnabled,
		}).Insert()
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// 运行配置在调用方的事务里按租户、配置键读取，只认启用的配置。防的情形：另开连接读不到调用方事务里刚保存的值；
// 漏了租户条件读到别的租户的同名配置；漏了配置键读到本租户的任意一条配置；停用的配置仍然生效。
func TestRuntimeConfigReadsTheTenantsEnabledKeyInTheCallerTransactionPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	// 上下文不带事务：读取只能经参数 tx 看到下面写入、没有提交的配置。事务最后回滚。
	ctx := context.Background()
	tx, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	suffix := snowflake.GenID()
	tenant, otherTenant := fmt.Sprintf("cfg_read_%d", suffix), fmt.Sprintf("cfg_other_%d", suffix)
	for _, id := range []string{tenant, otherTenant} {
		if err := pgtest.CreateTenantTx(ctx, tx, id); err != nil {
			t.Fatal(err)
		}
	}
	// 这些键都没有定义，读不到配置行时返回「没有」，不会落到定义的默认值或平台值上。
	enabledKey := fmt.Sprintf("test.runtime.enabled_%d", suffix)
	otherTenantKey := fmt.Sprintf("test.runtime.other_tenant_%d", suffix)
	disabledKey := fmt.Sprintf("test.runtime.disabled_%d", suffix)
	for _, row := range []struct {
		tenant, key, value string
		status             int
	}{
		{otherTenant, otherTenantKey, "other-tenant-value", consts.StatusEnabled},
		{tenant, disabledKey, "disabled-value", 0},
		{tenant, enabledKey, "enabled-value", consts.StatusEnabled},
	} {
		if err := insertRuntimeConfigTx(ctx, tx, row.tenant, row.key, row.value, row.status); err != nil {
			t.Fatal(err)
		}
	}

	if value, ok, err := Config().RuntimeValueForTenantTx(ctx, tx, tenant, enabledKey); err != nil || !ok || value != "enabled-value" {
		t.Errorf("the tenant's enabled config saved in the caller's transaction must be read, got %q ok=%v err=%v", value, ok, err)
	}
	if value, ok, err := Config().RuntimeValueForTenantTx(ctx, tx, tenant, otherTenantKey); err != nil || ok {
		t.Errorf("another tenant's config must not be read for this tenant, got %q ok=%v err=%v", value, ok, err)
	}
	if value, ok, err := Config().RuntimeValueForTenantTx(ctx, tx, tenant, disabledKey); err != nil || ok {
		t.Errorf("a disabled config must not take effect, got %q ok=%v err=%v", value, ok, err)
	}
}

// 系统时区只读平台运行配置 system.timezone：没有保存过时用定义里的默认值 Asia/Shanghai，平台改了时区后应用运行配置，
// 进程时区随之改变。防的情形：读了别的键或配置文件，页面上改了时区却不生效。
func TestSystemTimezoneFollowsThePlatformRuntimeConfigPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	original := time.Local
	t.Cleanup(func() { time.Local = original })

	time.Local = time.UTC
	if err := Config().ApplyRuntimeChange(ctx, "system.timezone"); err != nil {
		t.Fatal(err)
	}
	if got := time.Local.String(); got != "Asia/Shanghai" {
		t.Errorf("an unsaved system timezone must apply the definition default, got %s", got)
	}

	commitPlatformTimezone(t, "Europe/Berlin")
	if err := Config().ApplyRuntimeChange(ctx, "system.timezone"); err != nil {
		t.Fatal(err)
	}
	if got := time.Local.String(); got != "Europe/Berlin" {
		t.Errorf("the saved platform timezone must become the process timezone, got %s", got)
	}
}

// 进程级配置（系统时区、指标与链路追踪）只在保存的节点立即生效，其他节点靠后台定时刷新：每个刷新周期重新读库并应用一次，
// ctx 结束后停止。防的情形：别的节点改了时区或监控配置，本节点一直沿用启动时的值；刷新只覆盖其中一部分；刷新协程停不下来。
// 刷新周期是一分钟，测试在 synctest 的虚拟时钟里推进时间。
func TestRuntimeRefreshReappliesProcessConfigEveryIntervalPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	original := time.Local
	t.Cleanup(func() { time.Local = original })
	var observabilityApplied atomic.Int32
	previous := applyObservabilitySettings
	applyObservabilitySettings = func(context.Context, observability.Settings) error {
		observabilityApplied.Add(1)
		return nil
	}
	t.Cleanup(func() { applyObservabilitySettings = previous })
	commitPlatformTimezone(t, "Europe/Berlin")
	time.Local = time.UTC

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		Config().StartRuntimeRefresh(ctx)
		time.Sleep(runtimeRefreshInterval - time.Second)
		synctest.Wait()
		if got := time.Local.String(); got != "UTC" || observabilityApplied.Load() != 0 {
			t.Errorf("nothing is reapplied before the first interval, got timezone %s and %d observability applies", got, observabilityApplied.Load())
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if got := time.Local.String(); got != "Europe/Berlin" || observabilityApplied.Load() != 1 {
			t.Errorf("the first interval must reapply the saved timezone and observability settings, got timezone %s and %d observability applies", got, observabilityApplied.Load())
		}
		time.Local = time.UTC
		time.Sleep(runtimeRefreshInterval)
		synctest.Wait()
		if got := time.Local.String(); got != "Europe/Berlin" || observabilityApplied.Load() != 2 {
			t.Errorf("every interval must reapply the process configuration, got timezone %s and %d observability applies", got, observabilityApplied.Load())
		}
		cancel()
		time.Sleep(3 * runtimeRefreshInterval)
		synctest.Wait()
		if applied := observabilityApplied.Load(); applied != 2 {
			t.Errorf("refreshing must stop once the context ends, got %d observability applies", applied)
		}
	})
}
