package system

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
)

func adminUserLockedAt(now time.Time, lockedUntil *gtime.Time) bool {
	return lockedUntil != nil && lockedUntil.Time.After(now)
}

func (s *sAuth) recordFailureLockTx(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	username string,
	userId int64,
) error {
	maxAttempts := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.maxFailedAttempts", 5)
	if maxAttempts <= 0 {
		return nil
	}

	var target struct {
		Id          int64       `json:"id"`
		LockedUntil *gtime.Time `json:"locked_until"`
	}
	if err := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("id, locked_until").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		LockUpdate().
		Scan(&target); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if target.Id == 0 {
		return nil
	}

	lockMinutes := systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, "security.login.lockMinutes", 30)
	if lockMinutes <= 0 {
		lockMinutes = 30
	}
	now := gtime.Now()
	failureWindowStart := now.Add(-time.Duration(lockMinutes) * time.Minute)
	if target.LockedUntil != nil && target.LockedUntil.Time.After(failureWindowStart.Time) {
		failureWindowStart = target.LockedUntil
	}
	failures, err := dao.SysLoginLog.Ctx(ctx).TX(tx).
		Where(do.SysLoginLog{TenantId: tenantId, Username: username, Status: 2}).
		Where("login_time >= ?", failureWindowStart).
		Count()
	if err != nil {
		return err
	}
	if failures < maxAttempts {
		return nil
	}

	result, err := dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Data(do.AdminUser{LockedUntil: now.Add(time.Duration(lockMinutes) * time.Minute)}).
		Update()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return gerror.New("更新用户锁定状态失败")
	}
	return nil
}
