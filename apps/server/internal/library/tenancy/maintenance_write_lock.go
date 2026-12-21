package tenancy

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 开启维护时先等进行中的写事务结束（2026-12-21 维护人定）：维护开始前已经进来的写请求可能在维护开始后才提交，维护一开始就备份
// 会读到维护期间还在变的数据。做法是两把事务级 advisory lock：
//   - 写事务：会被维护拒绝的写（后台、会员门户、开放接口的写请求，平台租户发起的除外，见 guardsMaintenanceWrite）开租户事务时
//     先拿这个租户写锁和平台写锁的共享锁，拿到后用新的一条语句再查一次维护状态，在维护中就拒绝。读请求和后台任务不拿，
//     数据导出这类长时间的读、维护期间照常运行的备份和恢复都不会挡住维护，也不会和维护互相等。
//   - 开启维护：单个租户拿这个租户写锁的排他锁，平台整体拿平台写锁的排他锁，最多等 MaintenanceWriteWait；拿到后写维护记录、提交。
//     等不到就报错，维护记录不写入。
//
// 写事务要么在维护之前拿到锁（维护等它提交或回滚），要么在维护之后才拿到（重查时看到维护记录被拒）。PostgreSQL 在排他锁排队时
// 让后来的共享锁排在它后面，所以等待期间新来的写事务也在等，持续不断的写入不会让维护一直等下去；等待结束后它们要么被拒
// （维护已开始），要么照常继续（维护超时放弃）。后台任务仍按「选租户时跳过维护中的租户」处理，不等。

// MaintenanceWriteWait 是开启维护时最多等进行中的写事务多久（2026-12-21 维护人定 60 秒）。正常写请求在几十到几百毫秒内结束，
// 导入、批量操作可能要几十秒；超过它说明有异常的长事务，报错让管理员稍后再试，不进入维护。
const MaintenanceWriteWait = 60 * time.Second

const (
	// tenantWriteLockPrefix 加租户号是单个租户写锁的名字，platformWriteLock 是平台写锁的名字（按 hashtextextended 换成锁号）。
	tenantWriteLockPrefix = "tenant-writes:"
	platformWriteLock     = "platform-writes"
	// maintenanceWritesRunningKey、platformMaintenanceWritesRunningKey 是开启维护时等不到写事务结束的报错。
	maintenanceWritesRunningKey         = "tenancy.maintenance_writes_running"
	platformMaintenanceWritesRunningKey = "tenancy.platform_maintenance_writes_running"
)

// maintenanceWriteLockKey 是上下文里「哪个事务已经拿着哪个租户的写锁」的键。
type maintenanceWriteLockKey struct{}

type maintenanceWriteLock struct {
	tx       gdb.TX
	tenantId string
}

// guardsMaintenanceWrite 判断在 tenantId 上开的事务是不是要等维护的写事务：与 rejectMaintenanceScope 拒绝的范围相同。
// 平台租户不会进入维护，平台租户发起的请求（平台管理员操作这个租户）在维护期间照常可写，等它们没有意义；
// 开启维护的请求本身也是平台租户的请求，拿锁会让它等自己。
func guardsMaintenanceWrite(ctx context.Context, tenantId string) bool {
	return bizctx.WriteRequest(ctx) && bizctx.TenantID(ctx) != consts.DefaultTenantId && tenantId != consts.DefaultTenantId
}

// holdsMaintenanceWriteLock 判断上下文里有没有一个还没结束、已经拿着 tenantId 写锁的事务。并入请求事务的租户事务不重复加锁；
// 请求事务还开着时在同一个上下文上另开的租户事务（RequiresNew 的收尾）也不加：维护要等请求事务结束才能开始，它在请求事务
// 结束之前就提交了。拿它再去排队反而会卡住：维护在等请求事务，请求事务在等它，它在维护后面排队，数据库看不出这是死锁。
func holdsMaintenanceWriteLock(ctx context.Context, tenantId string) bool {
	held, ok := ctx.Value(maintenanceWriteLockKey{}).(maintenanceWriteLock)
	return ok && held.tenantId == tenantId && !held.tx.IsClosed()
}

// lockMaintenanceWriteTx 在要等维护的写事务里拿这个租户写锁和平台写锁的共享锁，再查一次维护状态：维护在这次请求读租户信息之后、
// 拿到锁之前开始时，这里拒绝。拿锁和重查必须是两条语句：读已提交隔离下每条语句开始时取快照，拿锁的那条语句看不到它等锁期间
// 提交的维护记录。返回的上下文记着这个事务已经拿着锁。
func lockMaintenanceWriteTx(ctx context.Context, tx gdb.TX, tenantId string) (context.Context, error) {
	if !guardsMaintenanceWrite(ctx, tenantId) || holdsMaintenanceWriteLock(ctx, tenantId) {
		return ctx, nil
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0)), pg_advisory_xact_lock_shared(hashtextextended($2, 0))`,
		tenantWriteLockPrefix+tenantId, platformWriteLock); err != nil {
		return ctx, err
	}
	inMaintenance, err := InMaintenanceTx(ctx, tx, tenantId)
	if err != nil {
		return ctx, err
	}
	if inMaintenance {
		return ctx, MaintenanceError()
	}
	return context.WithValue(ctx, maintenanceWriteLockKey{}, maintenanceWriteLock{tx: tx, tenantId: tenantId}), nil
}

// LockTenantWritesTx 在开启单个租户维护的事务里等这个租户进行中的写事务结束（拿它写锁的排他锁），最多等 wait，
// 等不到返回 tenancy.maintenance_writes_running。拿到后到事务结束前，这个租户新的写事务都在后面排队。
func LockTenantWritesTx(ctx context.Context, tx gdb.TX, tenantId string, wait time.Duration) error {
	return lockWritesExclusiveTx(ctx, tx, tenantWriteLockPrefix+tenantId, wait, maintenanceWritesRunningKey)
}

// LockPlatformWritesTx 同 LockTenantWritesTx，在开启平台整体维护的事务里等全部租户进行中的写事务结束。
func LockPlatformWritesTx(ctx context.Context, tx gdb.TX, wait time.Duration) error {
	return lockWritesExclusiveTx(ctx, tx, platformWriteLock, wait, platformMaintenanceWritesRunningKey)
}

func lockWritesExclusiveTx(ctx context.Context, tx gdb.TX, lockName string, wait time.Duration, timeoutKey string) error {
	err := lockExclusiveTx(ctx, tx, lockName, wait)
	if hasSQLState(err, sqlStateLockNotAvailable) {
		return inputerror.Invalid(timeoutKey, i18n.Params{"seconds": int(math.Ceil(wait.Seconds()))})
	}
	return err
}

// lockExclusiveTx 拿一把事务级 advisory lock 的排他锁，用事务内的 lock_timeout 限制等锁时间（之后的语句也按它，事务结束恢复
// 连接原值）；等不到时返回数据库的 sqlStateLockNotAvailable。不用 context 计时：lib/pq 取消查询后会把连接标成坏的。
func lockExclusiveTx(ctx context.Context, tx gdb.TX, lockName string, wait time.Duration) error {
	if _, err := tx.ExecContext(ctx, "SELECT set_config('lock_timeout', $1, true)", strconv.FormatInt(wait.Milliseconds(), 10)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockName)
	return err
}
