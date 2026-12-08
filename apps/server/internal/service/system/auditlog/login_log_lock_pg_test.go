package auditlog

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 能删除或清空登录日志的人不能借此把别人的登录失败计数清零：锁定统计窗口内计入锁定的失败记录保留到窗口结束，
// 其余日志照常删除。
func TestLoginLogDeleteKeepsLockCountingFailuresPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantId := consts.DefaultTenantId
		victim, ip := f.Username, "203.0.113.7"
		maxAttempts := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.maxFailedAttempts", 5)
		if maxAttempts <= 0 {
			return fmt.Errorf("the integration database must keep login failure locking enabled")
		}
		lockMinutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.lockMinutes", 30)
		if lockMinutes <= 0 {
			lockMinutes = 30
		}
		insert := func(status int, msg string, at *gtime.Time) (int64, error) {
			id := snowflake.GenID()
			_, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: id, TenantId: tenantId, Username: victim, Ip: ip, Status: status, Msg: msg, LoginTime: at}).Insert()
			return id, err
		}
		counting := make([]int64, 0, maxAttempts)
		for range maxAttempts {
			id, err := insert(2, LoginCredentialFailureKey, gtime.Now())
			if err != nil {
				return err
			}
			counting = append(counting, id)
		}
		expired, err := insert(2, LoginCredentialFailureKey, gtime.Now().Add(-time.Duration(lockMinutes)*time.Minute-time.Hour))
		if err != nil {
			return err
		}
		succeeded, err := insert(1, "auth.login_succeeded", gtime.Now())
		if err != nil {
			return err
		}
		notCounted, err := insert(2, "账号已停用", gtime.Now())
		if err != nil {
			return err
		}
		assertLocked := func(step string) error {
			locked, err := LoginFailureLockedTx(ctx, tx, tenantId, victim, ip, nil)
			if err != nil {
				return err
			}
			if !locked {
				return fmt.Errorf("%s: the failures in the lock window must keep the account locked for this IP", step)
			}
			return nil
		}
		if err := assertLocked("before deleting"); err != nil {
			return err
		}

		deleted, err := LoginLog().Delete(ctx, append(append([]int64{}, counting...), expired, succeeded, notCounted))
		if err != nil {
			return err
		}
		if deleted.Deleted != 3 || deleted.Retained != maxAttempts {
			return fmt.Errorf("delete must skip the %d lock-counting failures and remove the rest, got %+v", maxAttempts, deleted)
		}
		if err := assertLocked("after deleting"); err != nil {
			return err
		}
		if err := assertRows(ctx, tx, counting, true); err != nil {
			return err
		}
		if err := assertRows(ctx, tx, []int64{expired, succeeded, notCounted}, false); err != nil {
			return err
		}

		outsideWindow, err := insert(2, LoginCredentialFailureKey, gtime.Now().Add(-time.Duration(lockMinutes)*time.Minute-time.Hour))
		if err != nil {
			return err
		}
		cleaned, err := LoginLog().Clean(ctx)
		if err != nil {
			return err
		}
		if cleaned.Retained < maxAttempts || cleaned.Deleted < 1 {
			return fmt.Errorf("clean must keep the lock-counting failures and remove older logs, got %+v", cleaned)
		}
		if err := assertLocked("after cleaning"); err != nil {
			return err
		}
		if err := assertRows(ctx, tx, counting, true); err != nil {
			return err
		}
		return assertRows(ctx, tx, []int64{outsideWindow}, false)
	})
}

func assertRows(ctx context.Context, tx gdb.TX, ids []int64, kept bool) error {
	count, err := dao.SysLoginLog.Ctx(ctx).TX(tx).WhereIn("id", ids).Count()
	if err != nil {
		return err
	}
	if want := map[bool]int{true: len(ids), false: 0}[kept]; count != want {
		return fmt.Errorf("login log rows %v: %d remain, want %d", ids, count, want)
	}
	return nil
}
