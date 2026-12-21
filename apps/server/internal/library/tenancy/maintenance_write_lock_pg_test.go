package tenancy

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// shortMaintenanceWait 是测试里开启维护等写事务的上限，代替 60 秒的 MaintenanceWriteWait。
const shortMaintenanceWait = 300 * time.Millisecond

// tenantWriteContext 是租户自己的写请求（会被维护拒绝的写）的上下文。
func tenantWriteContext(tenantID string) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, WriteRequest: true})
}

// holdTenantTx 在 ctx 上开一个 tenantID 的租户事务并停住，返回事务连接的 pg_backend_pid 和放行函数（放行后等事务结束，返回它的结果）。
func holdTenantTx(t *testing.T, ctx context.Context, tenantID string) (int, func() error) {
	t.Helper()
	started := make(chan int, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			pid, err := tx.GetValue("SELECT pg_backend_pid()")
			if err != nil {
				return err
			}
			started <- pid.Int()
			<-release
			return nil
		})
	}()
	var pid int
	select {
	case pid = <-started:
	case err := <-done:
		t.Fatalf("the held tenant transaction ended before it started: %v", err)
	}
	var once sync.Once
	var result error
	finish := func() error {
		once.Do(func() {
			close(release)
			result = <-done
		})
		return result
	}
	t.Cleanup(func() { _ = finish() })
	return pid, finish
}

// enterMaintenanceLocks 在新事务里像开启维护那样拿写锁的排他锁（平台整体或单个租户），拿到后回滚。
func enterMaintenanceLocks(tenantID string, wait time.Duration) error {
	return g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if tenantID == "" {
			return LockPlatformWritesTx(ctx, tx, wait)
		}
		return LockTenantWritesTx(ctx, tx, tenantID, wait)
	})
}

func expectKey(t *testing.T, err error, key, what string) {
	t.Helper()
	if message, _ := inputerror.Message(err); message.Key != key {
		t.Fatalf("%s: want %s, got %v", what, key, err)
	}
}

// 开启维护只等会被维护拒绝的写事务：租户自己的写事务开着时，单个租户维护和平台整体维护都等到上限报错（等完写事务照常提交），
// 写事务结束后马上拿到；读事务和平台租户发起的写（平台管理员操作这个租户，维护期间照常可写）不挡维护。
func TestEnteringMaintenanceWaitsOnlyForTenantWritesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	read := context.Background()
	notBlocking := map[string]context.Context{
		"a read":           read,
		"a platform write": bizctx.WithValues(read, bizctx.Values{TenantID: consts.DefaultTenantId, WriteRequest: true}),
	}
	for name, ctx := range notBlocking {
		_, release := holdTenantTx(t, ctx, tenantID)
		if err := enterMaintenanceLocks(tenantID, shortMaintenanceWait); err != nil {
			t.Fatalf("%s must not hold up tenant maintenance: %v", name, err)
		}
		if err := enterMaintenanceLocks("", shortMaintenanceWait); err != nil {
			t.Fatalf("%s must not hold up platform maintenance: %v", name, err)
		}
		if err := release(); err != nil {
			t.Fatal(err)
		}
	}

	_, release := holdTenantTx(t, tenantWriteContext(tenantID), tenantID)
	expectKey(t, enterMaintenanceLocks(tenantID, shortMaintenanceWait), maintenanceWritesRunningKey, "tenant maintenance while a write is open")
	expectKey(t, enterMaintenanceLocks("", shortMaintenanceWait), platformMaintenanceWritesRunningKey, "platform maintenance while a write is open")
	if err := release(); err != nil {
		t.Fatalf("the write must still commit after maintenance gave up: %v", err)
	}
	if err := enterMaintenanceLocks(tenantID, shortMaintenanceWait); err != nil {
		t.Fatalf("tenant maintenance after the write ended: %v", err)
	}
}

// 写请求读租户信息时维护还没开始、开租户事务时维护正在开启：写事务排在开启维护的事务后面，等它提交后重查，按维护拒绝，
// 不会在维护开始之后写入。单个租户维护和平台整体维护都一样。
func TestWriteQueuedBehindMaintenanceIsRejectedOnceItStartsPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	cases := map[string]struct {
		enter func(ctx context.Context, tx gdb.TX) error
		leave func() error
	}{
		"tenant maintenance": {
			enter: func(ctx context.Context, tx gdb.TX) error {
				if err := LockTenantWritesTx(ctx, tx, tenantID, time.Second); err != nil {
					return err
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenantID)
				return err
			},
			leave: func() error {
				_, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenantID)
				return err
			},
		},
		"platform maintenance": {
			enter: func(ctx context.Context, tx gdb.TX) error {
				if err := LockPlatformWritesTx(ctx, tx, time.Second); err != nil {
					return err
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO public.platform_maintenance (id, started_by_name) VALUES (true, 'admin')`)
				return err
			},
			leave: func() error {
				_, err := g.DB().Exec(context.Background(), "DELETE FROM public.platform_maintenance")
				return err
			},
		},
	}
	for name, c := range cases {
		entered := false
		writeErr, err := pgtest.ContendWithHeldLocks(context.Background(), c.enter, func() error {
			return WithTenantContext(tenantWriteContext(tenantID), tenantID, func(context.Context, gdb.TX) error {
				entered = true
				return nil
			})
		})
		if leaveErr := c.leave(); leaveErr != nil {
			t.Fatal(leaveErr)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		expectKey(t, writeErr, "tenancy.tenant_in_maintenance", name+": a write that waited for maintenance to start")
		if entered {
			t.Fatalf("%s: the write must not run once maintenance has started", name)
		}
	}
}

// 写事务开着时，同一个上下文上并入它或另开的租户事务（RequiresNew 的收尾）不再拿锁，不会排到正在等这个写事务的开启维护后面：
// 排上去就是维护等写事务、写事务等收尾、收尾等维护，数据库看不出来，只能等到开启维护超时。
func TestTransactionsInsideAnOpenWriteDoNotQueueBehindMaintenancePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	maintenanceErr := make(chan error, 1)
	maintenanceDone := make(chan struct{})
	err := WithTenantContext(tenantWriteContext(tenantID), tenantID, func(ctx context.Context, tx gdb.TX) error {
		pid, err := tx.GetValue("SELECT pg_backend_pid()")
		if err != nil {
			return err
		}
		go func() {
			defer close(maintenanceDone)
			maintenanceErr <- enterMaintenanceLocks(tenantID, 5*time.Second)
		}()
		if err := pgtest.WaitForLockWaiter(context.Background(), pid.Int(), maintenanceDone); err != nil {
			return err
		}
		started := time.Now()
		if err := WithNewTenantContext(ctx, tenantID, func(context.Context, gdb.TX) error { return nil }); err != nil {
			return err
		}
		if err := WithTenantContext(ctx, tenantID, func(context.Context, gdb.TX) error { return nil }); err != nil {
			return err
		}
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Errorf("transactions inside the open write waited %v behind maintenance", elapsed)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-maintenanceErr; err != nil {
		t.Fatalf("maintenance must start once the write ends: %v", err)
	}
}

// BenchmarkTenantTransactionPostgres 比较读事务和要等维护的写事务开一个空的租户事务的耗时：写事务多一条拿锁的语句和一条重查维护的语句。
// 运行：go test ./internal/library/tenancy -run '^$' -bench TenantTransactionPostgres
func BenchmarkTenantTransactionPostgres(b *testing.B) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		b.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL benchmarks")
	}
	tenantID := "bench_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	pgtest.UseTenant(b, tenantID)
	contexts := []struct {
		name string
		ctx  context.Context
	}{
		{"read", context.Background()},
		{"write", tenantWriteContext(tenantID)},
	}
	for _, c := range contexts {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				if err := WithTenantContext(c.ctx, tenantID, func(context.Context, gdb.TX) error { return nil }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
