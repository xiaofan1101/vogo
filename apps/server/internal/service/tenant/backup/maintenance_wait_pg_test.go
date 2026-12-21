package backup

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// maintenanceEntry 是测试里开启一种维护（单个租户或平台整体）的方法、数维护记录和删掉维护记录的语句。
type maintenanceEntry struct {
	enter      func(ctx context.Context) error
	recordSQL  string
	recordArgs []any
	timeoutKey string
}

// maintenanceEntries 返回两种维护的开启方法；测试结束时直接删掉维护记录：经 service 解除有前提（没有靠平台整体维护在做的任务），
// 别的测试留下的排队任务会让解除失败，平台整体维护一直开着会挡住之后的测试。
func maintenanceEntries(t *testing.T, tenantID string) map[string]maintenanceEntry {
	t.Helper()
	entries := map[string]maintenanceEntry{
		"tenant": {
			enter:      func(ctx context.Context) error { return Default().SetManualMaintenance(ctx, tenantID, true) },
			recordSQL:  "public.tenant_maintenance WHERE tenant_id=$1",
			recordArgs: []any{tenantID},
			timeoutKey: "tenancy.maintenance_writes_running",
		},
		"platform": {
			enter:      func(ctx context.Context) error { return Default().SetPlatformMaintenance(ctx, true) },
			recordSQL:  "public.platform_maintenance",
			timeoutKey: "tenancy.platform_maintenance_writes_running",
		},
	}
	t.Cleanup(func() {
		for _, entry := range entries {
			leaveMaintenance(t, entry)
		}
	})
	return entries
}

func leaveMaintenance(t *testing.T, entry maintenanceEntry) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+entry.recordSQL, entry.recordArgs...); err != nil {
		t.Fatal(err)
	}
}

// startTenantWrite 开一个租户自己的写事务（租户写请求）并停住，返回事务连接的 pg_backend_pid 和放行函数（返回写事务的结果）。
func startTenantWrite(t *testing.T, tenantID string) (int, func() error) {
	t.Helper()
	write := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, WriteRequest: true})
	started, release, done := make(chan int, 1), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- tenancy.WithTenantContext(write, tenantID, func(ctx context.Context, tx gdb.TX) error {
			pid, err := tx.GetValue("SELECT pg_backend_pid()")
			if err != nil {
				return err
			}
			started <- pid.Int()
			<-release
			return nil
		})
	}()
	select {
	case pid := <-started:
		return pid, func() error {
			close(release)
			return <-done
		}
	case err := <-done:
		t.Fatalf("the tenant write ended before it started: %v", err)
		return 0, nil
	}
}

func countMaintenance(t *testing.T, entry maintenanceEntry) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM "+entry.recordSQL, entry.recordArgs...)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

// 开启维护（单个租户、平台整体）时有一个进行中的写事务：等它提交后才返回成功，之后这个租户新的写事务被拒。
func TestEnteringMaintenanceWaitsForTheOpenWritePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := memberRestoreContext()
	for name, entry := range maintenanceEntries(t, tenantID) {
		pid, release := startTenantWrite(t, tenantID)
		entered := make(chan error, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			entered <- entry.enter(ctx)
		}()
		if err := pgtest.WaitForLockWaiter(context.Background(), pid, done); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-entered:
			t.Fatalf("%s maintenance must wait for the open write, returned %v", name, err)
		default:
		}
		if err := release(); err != nil {
			t.Fatalf("%s: the open write must commit: %v", name, err)
		}
		if err := <-entered; err != nil {
			t.Fatalf("%s maintenance after the write committed: %v", name, err)
		}
		write := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, WriteRequest: true})
		err := tenancy.WithTenantContext(write, tenantID, func(context.Context, gdb.TX) error { return nil })
		if e := bizfixture.ExpectClientError(err, "tenancy.tenant_in_maintenance"); e != nil {
			t.Fatalf("a new write during %s maintenance: %v", name, e)
		}
		leaveMaintenance(t, entry)
	}
}

// 写事务超过等待上限还没结束：开启维护报「请稍后再试」，维护记录没写入；写事务照常提交。
func TestEnteringMaintenanceGivesUpWhenAWriteRunsTooLongPostgres(t *testing.T) {
	previous := maintenanceWriteWait
	maintenanceWriteWait = 300 * time.Millisecond
	t.Cleanup(func() { maintenanceWriteWait = previous })
	tenantID := pgtest.NewTenant(t)
	ctx := memberRestoreContext()
	for name, entry := range maintenanceEntries(t, tenantID) {
		_, release := startTenantWrite(t, tenantID)
		err := entry.enter(ctx)
		if e := bizfixture.ExpectClientError(err, entry.timeoutKey); e != nil {
			t.Fatalf("%s maintenance while a write runs too long: %v", name, e)
		}
		if count := countMaintenance(t, entry); count != 0 {
			t.Fatalf("%s maintenance must not be recorded after giving up, got %d rows", name, count)
		}
		if err := release(); err != nil {
			t.Fatalf("%s: the long write must still commit: %v", name, err)
		}
	}
}
